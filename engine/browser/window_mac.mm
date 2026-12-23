#include "project_b/engine/browser/window.h"

#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>

#include <algorithm>
#include <cmath>
#include <string_view>
#include <utility>
#include <vector>

#include "base/apple/foundation_util.h"
#include "base/command_line.h"
#include "base/functional/callback.h"
#include "base/strings/sys_string_conversions.h"
#include "base/time/time.h"
#include "components/input/native_web_keyboard_event.h"
#include "content/public/browser/web_contents.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/resize_pages.h"
#include "project_b/engine/browser/timeline.h"
#include "project_b/engine/browser/video_window.h"
#include "third_party/skia/include/core/SkRegion.h"
#include "ui/gfx/geometry/rect_conversions.h"
#include "ui/gfx/mac/coordinate_conversion.h"

// A part of the title bar that is the app's. AppKit asks every view, privately, which
// part of the title bar it needs, and gives the rest to the window server, which moves
// the window from there by itself, without asking the app. Our views are transparent
// and need none, so one of these covers each part that is not a drag area. It draws
// nothing, and the container's hitTest: never returns it.
@interface PBAppAreaView : NSView
@end

@implementation PBAppAreaView

- (NSRect)_opaqueRectForWindowMoveWhenInTitlebar {
  return self.bounds;
}

@end

namespace {

// Everything the window manager tracks in a window, as the region outlines draw it.
struct Outlines {
  std::vector<project_b::Window::Region> regions;
  // Each shown page's tab and where it is. Not the pages themselves: a tab can close
  // while its outline is still drawn.
  std::vector<std::pair<int64_t, gfx::RectF>> pages;
  gfx::RectF controls;
  double frame_width = 0;
};

NSColor* Hex(uint32_t rgb) {
  return [NSColor colorWithSRGBRed:((rgb >> 16) & 0xff) / 255.0
                             green:((rgb >> 8) & 0xff) / 255.0
                              blue:(rgb & 0xff) / 255.0
                             alpha:1];
}

}  // namespace

// --pb-show-regions, the Show window regions flag: a 1px border around every rectangle
// the window manager tracks, one colour per kind, over everything else. It only draws:
// hitTest: never returns it, and it claims no part of the title bar, so the window drags
// and takes presses exactly as it does without it.
@interface PBRegionOutlineView : NSView
- (void)setOutlines:(const Outlines&)outlines;
@end

@implementation PBRegionOutlineView {
  Outlines _outlines;
}

- (void)setOutlines:(const Outlines&)outlines {
  _outlines = outlines;
  self.needsDisplay = YES;
}

// Shell coordinates measure y from the top, so this view does too.
- (BOOL)isFlipped {
  return YES;
}

- (NSView*)hitTest:(NSPoint)point {
  return nil;
}

- (NSRect)_opaqueRectForWindowMoveWhenInTitlebar {
  return NSZeroRect;
}

- (void)stroke:(gfx::RectF)r color:(uint32_t)rgb dash:(CGFloat)dash {
  if (r.IsEmpty()) {
    return;
  }
  NSBezierPath* path = [NSBezierPath
      bezierPathWithRect:NSInsetRect(NSMakeRect(r.x(), r.y(), r.width(), r.height()),
                                     0.5, 0.5)];
  path.lineWidth = 1;
  if (dash > 0) {
    const CGFloat pattern[] = {dash, dash * 0.75};
    [path setLineDash:pattern count:2 phase:0];
  }
  [Hex(rgb) setStroke];
  [path stroke];
}

// Bottom to top: the frame band, the pages, the shell, the drag areas and the window
// buttons.
- (void)drawRect:(NSRect)dirty {
  const NSSize size = self.bounds.size;
  const double band = _outlines.frame_width;
  [self stroke:gfx::RectF(band, band, size.width - 2 * band, size.height - 2 * band)
         color:0x9ca3af
          dash:2];
  NSDictionary* label = @{
    NSFontAttributeName : [NSFont systemFontOfSize:10],
    NSForegroundColorAttributeName : Hex(0x16a34a),
    NSBackgroundColorAttributeName : [NSColor colorWithWhite:1 alpha:0.85],
  };
  for (const auto& [tab, rect] : _outlines.pages) {
    [self stroke:rect color:0x16a34a dash:0];
    [[NSString stringWithFormat:@"tab %lld", tab]
           drawAtPoint:NSMakePoint(rect.x() + 3, rect.y() + 2)
        withAttributes:label];
  }
  for (const project_b::Window::Region& r : _outlines.regions) {
    if (r.area == project_b::Window::Area::kShell) {
      [self stroke:r.rect color:0xdc2626 dash:0];
    }
  }
  for (const project_b::Window::Region& r : _outlines.regions) {
    if (r.area == project_b::Window::Area::kDrag) {
      [self stroke:r.rect color:0x2563eb dash:4];
    }
  }
  [self stroke:_outlines.controls color:0xa855f7 dash:0];
}

@end

@class PBDropView;

// Answers the OS hit test by walking the layout's regions. Content's own views ask this
// same question, so a view that loses the answer ignores the event (see
// shouldIgnoreMouseEvent: in content/app_shim_remote_cocoa/render_widget_host_view_cocoa.mm).
//
// In a drag area the answer is nil, so the event falls through to the window's own
// frame, which zooms on a double-click. The window server moves the window from a drag
// area by itself, because the app areas leave it to the server.
@interface PBContainerView : NSView
@property(nonatomic, weak) NSView* shellView;
#if BUILDFLAG(PB_EXTENSIONS)
// Floats over the shell and the pages, and takes the presses inside it: an
// extension's popup.
@property(nonatomic, strong) NSView* popupView;
#endif
// Holds every page view the window has shown; those it shows now are the only ones not
// hidden.
@property(nonatomic, strong) NSView* pages;
// Over every other view that takes drags.
@property(nonatomic, strong) PBDropView* dropView;
// Runs when the window turns light or dark, by its theme or the system's.
@property(nonatomic, copy) void (^onAppearance)(void);
- (void)setRegions:(std::vector<project_b::Window::Region>)regions;
- (const std::vector<project_b::Window::Region>&)regions;
@end

@implementation PBContainerView {
  std::vector<project_b::Window::Region> _regions;
  NSMutableArray<PBAppAreaView*>* _appAreas;
}

@synthesize shellView = _shellView;
#if BUILDFLAG(PB_EXTENSIONS)
@synthesize popupView = _popupView;
#endif
@synthesize pages = _pages;
@synthesize dropView = _dropView;
@synthesize onAppearance = _onAppearance;

- (void)viewDidChangeEffectiveAppearance {
  [super viewDidChangeEffectiveAppearance];
  if (_onAppearance) {
    _onAppearance();
  }
}

- (const std::vector<project_b::Window::Region>&)regions {
  return _regions;
}

- (void)setRegions:(std::vector<project_b::Window::Region>)regions {
  _regions = std::move(regions);
  [self updateAppAreas];
}

// The app's areas are everything but the drag areas, as hitTest: answers them: the
// regions are in order, so the part of a drag area an earlier region holds, such as a
// control in a bar that drags, stays the app's.
- (void)updateAppAreas {
  const NSSize size = self.bounds.size;
  SkRegion app(SkIRect::MakeWH(std::ceil(size.width), std::ceil(size.height)));
  SkRegion earlier;
  for (const project_b::Window::Region& r : _regions) {
    if (r.area == project_b::Window::Area::kDrag) {
      const gfx::Rect drag = gfx::ToEnclosedRect(r.rect);
      SkRegion moves(SkIRect::MakeXYWH(drag.x(), drag.y(), drag.width(), drag.height()));
      moves.op(earlier, SkRegion::kDifference_Op);
      app.op(moves, SkRegion::kDifference_Op);
    }
    const gfx::Rect held = gfx::ToEnclosingRect(r.rect);
    earlier.op(SkIRect::MakeXYWH(held.x(), held.y(), held.width(), held.height()),
               SkRegion::kUnion_Op);
  }
  for (PBAppAreaView* view in _appAreas) {
    [view removeFromSuperview];
  }
  _appAreas = [NSMutableArray array];
  for (SkRegion::Iterator it(app); !it.done(); it.next()) {
    const SkIRect& r = it.rect();
    // Shell rectangles measure y from the top; Cocoa measures it from the bottom.
    PBAppAreaView* view = [[PBAppAreaView alloc]
        initWithFrame:NSMakeRect(r.x(), size.height - r.bottom(), r.width(),
                                 r.height())];
    [_appAreas addObject:view];
    [self addSubview:view];
  }
}

- (NSView*)hitTest:(NSPoint)point {
  // The point is in our superview's coordinates, and our subviews want ours.
  NSPoint p = [self convertPoint:point fromView:self.superview];
  if (!NSPointInRect(p, self.bounds)) {
    return nil;
  }
#if BUILDFLAG(PB_EXTENSIONS)
  if (self.popupView && NSPointInRect(p, self.popupView.frame)) {
    return [self.popupView hitTest:p];
  }
#endif
  // Shell rectangles measure y from the top; Cocoa measures it from the bottom.
  const float y = self.bounds.size.height - p.y;
  for (const project_b::Window::Region& r : _regions) {
    if (!r.rect.Contains(p.x, y)) {
      continue;
    }
    if (r.area == project_b::Window::Area::kDrag) {
      return nil;
    }
    if (r.area == project_b::Window::Area::kShell) {
      return [self.shellView hitTest:p];
    }
    break;
  }
  // hitTest: skips hidden views, so this finds the shown page there or nothing.
  NSView* page = [self.pages hitTest:p];
  return page && page != self.pages ? page : self;
}

@end

// Takes every drag over the window and hands it to the view a press there would reach.
//
// AppKit never asks hitTest: where a drag goes: it gives it to the topmost view that takes
// drags, which was the shell's, over every page. So this view is the topmost, and asks the
// container. It draws nothing, takes no presses and claims no part of the title bar.
//
// It only passes the drag on. What a page may learn of it, and when, stays content's to say.
// A drag of the shell's own, such as a tab, stays with the shell: no page hears of it.
@interface PBDropView : NSView
@end

@implementation PBDropView {
  __weak NSView* _over;
}

- (NSView*)hitTest:(NSPoint)point {
  return nil;
}

- (NSRect)_opaqueRectForWindowMoveWhenInTitlebar {
  return NSZeroRect;
}

// The view under the drag that takes drags, or nil: a page, the shell, an extension's popup.
- (NSView*)targetOf:(id<NSDraggingInfo>)sender {
  PBContainerView* container =
      base::apple::ObjCCastStrict<PBContainerView>(self.superview);
  NSView* source = base::apple::ObjCCast<NSView>(sender.draggingSource);
  PBContainerView* home =
      base::apple::ObjCCast<PBContainerView>(source.window.contentView);
  if (home && home.shellView == source) {
    return container.shellView;
  }
  NSView* view =
      [container hitTest:[container.superview convertPoint:sender.draggingLocation
                                                  fromView:nil]];
  while (view && view != container && !view.registeredDraggedTypes.count) {
    view = view.superview;
  }
  return view == container ? nil : view;
}

- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)sender {
  return [self draggingUpdated:sender];
}

// A drag that crosses from one view to another leaves the first and enters the second.
- (NSDragOperation)draggingUpdated:(id<NSDraggingInfo>)sender {
  NSView* target = [self targetOf:sender];
  if (target == _over) {
    return target ? [target draggingUpdated:sender] : NSDragOperationNone;
  }
  [_over draggingExited:sender];
  _over = target;
  return target ? [target draggingEntered:sender] : NSDragOperationNone;
}

- (void)draggingExited:(id<NSDraggingInfo>)sender {
  [_over draggingExited:sender];
  _over = nil;
}

// The drop goes to the view that last answered for the drag, and to no other.
- (BOOL)performDragOperation:(id<NSDraggingInfo>)sender {
  NSView* target = _over;
  _over = nil;
  return target ? [target performDragOperation:sender] : NO;
}

@end

// Holds the pages, and moves them itself as the window is resized (ResizePages): AppKit's
// autoresizing knows one page's margins, and would grow each page of a split by the whole
// change, over its neighbour. A hidden page grows as if alone, so it is near its size once
// shown.
@interface PBPagesView : NSView
@end

@implementation PBPagesView

- (void)resizeSubviewsWithOldSize:(NSSize)old {
  const NSSize size = self.bounds.size;
  NSMutableArray<NSView*>* shown = [NSMutableArray array];
  for (NSView* page in self.subviews) {
    if (page.hidden) {
      [self resize:@[ page ] by:NSMakeSize(size.width - old.width, size.height - old.height)];
    } else {
      [shown addObject:page];
    }
  }
  [self resize:shown by:NSMakeSize(size.width - old.width, size.height - old.height)];
}

- (void)resize:(NSArray<NSView*>*)pages by:(NSSize)by {
  std::vector<gfx::RectF> rects;
  for (NSView* page in pages) {
    rects.emplace_back(page.frame);
  }
  size_t i = 0;
  for (const gfx::RectF& r : project_b::ResizePages(rects, by.width, by.height)) {
    pages[i++].frame = gfx::ToRoundedRect(r).ToCGRect();
  }
}

@end

// Private: the resize edge AppKit would resize from at a point in the window, or -1.
@interface NSWindow (PBPrivate)
- (long long)_resizeDirectionForMouseLocation:(CGPoint)location;
@end

// In a session with no real GUI the OS never makes us the key window. The driver can
// say we are, so focus behaves as it does on a real desktop. Never set otherwise.
@interface PBNSWindow : NSWindow
@property(nonatomic) BOOL forceKeyForDriver;
- (BOOL)movesFromAppAt:(NSPoint)point;
@end

@implementation PBNSWindow

@synthesize forceKeyForDriver = _forceKeyForDriver;

- (BOOL)isKeyWindow {
  return _forceKeyForDriver || [super isKeyWindow];
}

- (BOOL)isMainWindow {
  return _forceKeyForDriver || [super isMainWindow];
}

// On a desktop the OS takes the key window away whenever another app comes to the front,
// as another copy of the app does as it starts. Content's views hear of it from here, and
// from then on a view that becomes first responder no longer gives its page the keyboard,
// so the driver's clicks would land in a window whose pages never get focus. While the
// driver holds the window key it stays key, as a person's click on it would make it.
- (void)resignKeyWindow {
  if (_forceKeyForDriver) {
    return;
  }
  [super resignKeyWindow];
}

// Whether the app itself moves the window from a press here, a point in the window: a
// drag area below the title bar, outside the edges AppKit resizes from. The window server
// moves the window by itself from the drag areas in the title bar, but only there: below
// it the press falls through to the frame, which does nothing with it.
- (BOOL)movesFromAppAt:(NSPoint)point {
  return NSPointInRect(point, self.contentLayoutRect) &&
         [self.contentView hitTest:point] == nil &&
         [self _resizeDirectionForMouseLocation:point] == -1;
}

// A drag area below the title bar is title bar too. A press there hands the window to
// the window server to move, as Chrome's frame does (cr_mouseDownOnFrameView: in
// native_widget_mac_nswindow.mm). AppKit zooms on a double-click in the title bar by
// itself; a drag area below it gets the same, following the user's "double-click a
// window's title bar to" setting.
- (void)sendEvent:(NSEvent*)event {
  // The key window hears every move of the pointer, one over the floating video too, and a
  // page's view looks at its own window alone: it would light up what is behind the video and
  // put its own pointer back over the video's.
  if (event.type == NSEventTypeMouseMoved && project_b::PointerOverVideoWindow()) {
    return;
  }
  if (event.type == NSEventTypeLeftMouseDown &&
      [self movesFromAppAt:event.locationInWindow]) {
    [self performWindowDragWithEvent:event];
  }
  if (event.type == NSEventTypeLeftMouseUp && event.clickCount == 2 &&
      [self movesFromAppAt:event.locationInWindow]) {
    NSString* action = [NSUserDefaults.standardUserDefaults
        stringForKey:@"AppleActionOnDoubleClick"];
    if (!action || [action isEqualToString:@"Maximize"] ||
        [action isEqualToString:@"Fill"]) {
      [self performZoom:nil];
    } else if ([action isEqualToString:@"Minimize"]) {
      [self performMiniaturize:nil];
    }
    return;
  }
  [super sendEvent:event];
}

@end

@interface PBWindowDelegate : NSObject <NSWindowDelegate>
@property(nonatomic) base::RepeatingClosure onStateMayHaveChanged;
// Runs once the window has left full screen.
@property(nonatomic) base::RepeatingClosure onLeftFullScreen;
- (instancetype)initWithOnCloseAsked:(base::RepeatingClosure)onCloseAsked
                             onClose:(base::OnceClosure)onClose
                               onKey:(base::RepeatingClosure)onKey
                         onMinimised:
                             (base::RepeatingCallback<void(bool)>)onMinimised;
@end

@implementation PBWindowDelegate {
  base::RepeatingClosure _onCloseAsked;
  base::OnceClosure _onClose;
  base::RepeatingClosure _onKey;
  base::RepeatingCallback<void(bool)> _onMinimised;
}

@synthesize onStateMayHaveChanged = _onStateMayHaveChanged;
@synthesize onLeftFullScreen = _onLeftFullScreen;

- (instancetype)initWithOnCloseAsked:(base::RepeatingClosure)onCloseAsked
                             onClose:(base::OnceClosure)onClose
                               onKey:(base::RepeatingClosure)onKey
                         onMinimised:
                             (base::RepeatingCallback<void(bool)>)onMinimised {
  if ((self = [super init])) {
    _onCloseAsked = std::move(onCloseAsked);
    _onClose = std::move(onClose);
    _onKey = std::move(onKey);
    _onMinimised = std::move(onMinimised);
  }
  return self;
}

// The close button, performClose:, and never Window::Close, whose -close doesn't come here.
// Go hears a turn later, so a close with nothing to ask isn't inside AppKit's own.
- (BOOL)windowShouldClose:(NSWindow*)sender {
  base::SequencedTaskRunner::GetCurrentDefault()->PostTask(FROM_HERE,
                                                           _onCloseAsked);
  return NO;
}

- (void)windowWillClose:(NSNotification*)notification {
  std::move(_onClose).Run();
}

- (void)windowDidBecomeKey:(NSNotification*)notification {
  _onKey.Run();
}

- (void)windowDidMove:(NSNotification*)notification {
  if (_onStateMayHaveChanged) {
    _onStateMayHaveChanged.Run();
  }
}

- (void)windowDidMiniaturize:(NSNotification*)notification {
  _onMinimised.Run(true);
  if (_onStateMayHaveChanged) {
    _onStateMayHaveChanged.Run();
  }
}

- (void)windowDidDeminiaturize:(NSNotification*)notification {
  _onMinimised.Run(false);
  if (_onStateMayHaveChanged) {
    _onStateMayHaveChanged.Run();
  }
}

- (void)windowDidResize:(NSNotification*)notification {
  if (_onStateMayHaveChanged) {
    _onStateMayHaveChanged.Run();
  }
}

// The toolbar exists only to size the title bar. In full screen AppKit would show it as
// an opaque strip over the content, so it goes away for the duration. Chrome has no
// NSToolbar at all and draws its own, which is why it never shows this strip.
- (void)windowWillEnterFullScreen:(NSNotification*)notification {
  [notification.object toolbar].visible = NO;
}

- (void)windowDidEnterFullScreen:(NSNotification*)notification {
  if (_onStateMayHaveChanged) {
    _onStateMayHaveChanged.Run();
  }
}

// The toolbar comes back once the window is windowed again; set during the transition
// it stays hidden. The buttons take their place beside it a turn later, so the report
// goes out now and once more then.
- (void)windowDidExitFullScreen:(NSNotification*)notification {
  [notification.object toolbar].visible = YES;
  _onLeftFullScreen.Run();
  if (_onStateMayHaveChanged) {
    _onStateMayHaveChanged.Run();
    base::RepeatingClosure again = _onStateMayHaveChanged;
    dispatch_async(dispatch_get_main_queue(), ^{
      again.Run();
    });
  }
}

@end

namespace project_b {

struct Window::Impl {
  PBNSWindow* __strong window;
  PBContainerView* __strong container;
  // The sharing picker while it is open.
  NSSharingServicePicker* __strong share_picker;
  PBWindowDelegate* __strong delegate;
  size_t ignored_stale_bounds = 0;
  uint32_t shown_rgb = 0;
  // The frame last painted; none yet.
  int64_t frame_rgb = -1;
  int64_t frame_rgb_dark = -1;
  // Our pages' background, light and dark, and the one painted under the pages now.
  int64_t page_rgb = -1;
  int64_t page_rgb_dark = -1;
  NSColor* __strong page_color;
  int theme = -1;
  double frame_width = -1;
  base::RepeatingCallback<void(const State&)> on_state;
  // The mode SetMode asked for from full screen, which comes once it has left it, or -1.
  int after_full_screen = -1;
  State last_state;
  // The region outlines, with --pb-show-regions only.
  PBRegionOutlineView* __strong outline;
  Outlines outlines;

  // Hands the outline view what the window tracks now, and keeps it over every other
  // view, which each of the window's other calls may have just added.
  void Outline() {
    if (!outline) {
      return;
    }
    outlines.controls = Controls();
    [outline setOutlines:outlines];
    if (container.subviews.lastObject != outline) {
      [container addSubview:outline positioned:NSWindowAbove relativeTo:nil];
    }
  }

  // The close and zoom buttons bound the controls. In full screen macOS hides them.
  gfx::RectF Controls() const {
    if (window.styleMask & NSWindowStyleMaskFullScreen) {
      return gfx::RectF();
    }
    NSButton* close_button = [window standardWindowButton:NSWindowCloseButton];
    NSButton* zoom_button = [window standardWindowButton:NSWindowZoomButton];
    if (!close_button || !zoom_button || close_button.hidden) {
      return gfx::RectF();
    }
    const NSRect close_frame = [close_button convertRect:close_button.bounds
                                                  toView:container];
    const NSRect zoom_frame = [zoom_button convertRect:zoom_button.bounds
                                                toView:container];
    // Shell coordinates measure y from the top.
    return gfx::RectF(NSMinX(close_frame),
                      container.bounds.size.height - NSMaxY(close_frame),
                      NSMaxX(zoom_frame) - NSMinX(close_frame),
                      NSHeight(close_frame));
  }

  // The radius macOS rounds this window's corners with. AppKit has no public getter
  // (macOS 26 SDK), so this asks the window itself through its private
  // -_cornerRadius, and reports 0 if a future AppKit drops it. The value depends on
  // the toolbar style, so it is read rather than assumed. Full screen has no corners.
  double CornerRadius() const {
    if (window.styleMask & NSWindowStyleMaskFullScreen) {
      return 0;
    }
    SEL selector = NSSelectorFromString(@"_cornerRadius");
    if (![window respondsToSelector:selector]) {
      return 0;
    }
    NSMethodSignature* signature = [window methodSignatureForSelector:selector];
    if (std::string_view(signature.methodReturnType) != @encode(double)) {
      return 0;
    }
    NSInvocation* invocation =
        [NSInvocation invocationWithMethodSignature:signature];
    invocation.selector = selector;
    [invocation invokeWithTarget:window];
    double radius = 0;
    [invocation getReturnValue:&radius];
    return radius;
  }

  // Paints the frame in the colour for the window's appearance now: light's, or dark's,
  // which differ only while no colour is picked.
  void PaintFrame() {
    if (frame_rgb < 0) {
      return;
    }
    const bool dark =
        [[container.effectiveAppearance bestMatchFromAppearancesWithNames:@[
          NSAppearanceNameAqua, NSAppearanceNameDarkAqua
        ]] isEqualToString:NSAppearanceNameDarkAqua];
    const uint32_t rgb = static_cast<uint32_t>(dark ? frame_rgb_dark : frame_rgb);
    NSColor* color = [NSColor colorWithSRGBRed:((rgb >> 16) & 0xff) / 255.0
                                         green:((rgb >> 8) & 0xff) / 255.0
                                          blue:(rgb & 0xff) / 255.0
                                         alpha:1];
    window.backgroundColor = color;
    // A layer's border is drawn above its sublayers, so this band sits over the page
    // and the shell alike; its corners take the window's radius in ReportState.
    container.layer.backgroundColor = color.CGColor;
    container.layer.borderColor = color.CGColor;
    container.layer.borderWidth = frame_width;

    if (page_rgb >= 0) {
      const uint32_t page = static_cast<uint32_t>(dark ? page_rgb_dark : page_rgb);
      page_color = [NSColor colorWithSRGBRed:((page >> 16) & 0xff) / 255.0
                                       green:((page >> 8) & 0xff) / 255.0
                                        blue:(page & 0xff) / 255.0
                                       alpha:1];
      for (NSView* view in container.pages.subviews) {
        PaintUnder(view);
      }
    }
  }

  // Under a page, our pages' background: one of ours is transparent until it paints its
  // own (PageTab), so it opens on its colour, not white or the frame.
  void PaintUnder(NSView* page) {
    if (!page_color) {
      return;
    }
    page.wantsLayer = YES;
    // At once: a layer's colour otherwise fades in, showing the frame colour as it does.
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    page.layer.backgroundColor = page_color.CGColor;
    [CATransaction commit];
  }

  void ReportState() {
    const State state = {
        .size = gfx::SizeF(container.bounds.size.width,
                           container.bounds.size.height),
        .controls = Controls(),
        .corner_radius = CornerRadius(),
        .full_screen = (window.styleMask & NSWindowStyleMaskFullScreen) != 0,
        .bounds = gfx::ScreenRectFromNSRect(window.frame),
        .minimised = static_cast<bool>(window.miniaturized),
        .zoomed = static_cast<bool>(window.zoomed),
    };
    if (state.size == last_state.size && state.controls == last_state.controls &&
        state.corner_radius == last_state.corner_radius &&
        state.full_screen == last_state.full_screen &&
        state.bounds == last_state.bounds &&
        state.minimised == last_state.minimised &&
        state.zoomed == last_state.zoomed) {
      return;
    }
    last_state = state;
    // The frame band the container draws follows the window's curve.
    container.layer.cornerRadius = state.corner_radius;
    Outline();
    on_state.Run(state);
  }
};

Window::Window(base::RepeatingClosure on_close_asked,
               base::OnceClosure on_close,
               base::RepeatingClosure on_key,
               base::RepeatingCallback<void(bool)> on_minimised)
    : impl_(std::make_unique<Impl>()) {
  impl_->window = [[PBNSWindow alloc]
      initWithContentRect:NSMakeRect(80, 120, 1280, 720)
                styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                          NSWindowStyleMaskMiniaturizable |
                          NSWindowStyleMaskResizable |
                          NSWindowStyleMaskFullSizeContentView
                  backing:NSBackingStoreBuffered
                    defer:NO];
  impl_->window.releasedWhenClosed = NO;
  impl_->window.title = base::SysUTF16ToNSString(kTitle);
  // The shell draws all the way to the top of the window, with the window buttons on it.
  // An empty unified toolbar puts the buttons 26px down, the centre of the shell's 44px
  // top row inside its 4px frame.
  impl_->window.titlebarAppearsTransparent = YES;
  impl_->window.titleVisibility = NSWindowTitleHidden;
  impl_->window.toolbar = [[NSToolbar alloc] initWithIdentifier:@"project-b"];
  impl_->window.toolbarStyle = NSWindowToolbarStyleUnified;
  impl_->window.acceptsMouseMovedEvents = YES;
  impl_->delegate =
      [[PBWindowDelegate alloc] initWithOnCloseAsked:std::move(on_close_asked)
                                             onClose:std::move(on_close)
                                               onKey:std::move(on_key)
                                         onMinimised:std::move(on_minimised)];
  impl_->delegate.onLeftFullScreen = base::BindRepeating(
      [](Window* self) {
        const int mode = std::exchange(self->impl_->after_full_screen, -1);
        if (mode != -1) {
          self->SetMode(mode);
        }
      },
      base::Unretained(this));
  impl_->window.delegate = impl_->delegate;

  impl_->container = [[PBContainerView alloc]
      initWithFrame:NSMakeRect(0, 0, 1280, 720)];
  impl_->container.wantsLayer = YES;
  impl_->window.contentView = impl_->container;
  Impl* impl = impl_.get();
  impl_->container.onAppearance = ^{
    impl->PaintFrame();
  };

  // The holder covers the window, and the pages in it keep their margins, so a page
  // follows a window resize in the same frame, before the shell has had a chance to say
  // anything.
  impl_->container.pages = [[PBPagesView alloc] initWithFrame:impl_->container.bounds];
  impl_->container.pages.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
  // Unseen until ShowPages. Transparent rather than hidden: content takes a page in a
  // hidden view as hidden, and it would only begin to draw once shown.
  impl_->container.pages.alphaValue = 0;
  [impl_->container addSubview:impl_->container.pages];

  impl_->container.dropView = [[PBDropView alloc] initWithFrame:impl_->container.bounds];
  impl_->container.dropView.autoresizingMask =
      NSViewWidthSizable | NSViewHeightSizable;

  if (base::CommandLine::ForCurrentProcess()->HasSwitch("pb-show-regions")) {
    impl_->outline =
        [[PBRegionOutlineView alloc] initWithFrame:impl_->container.bounds];
    impl_->outline.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    [impl_->container addSubview:impl_->outline];
  }
}

Window::~Window() {
  impl_->window.delegate = nil;
  impl_->container.onAppearance = nil;
}

// AppKit's cascade: the top left of the other window, then one step down and right of it.
void Window::PlaceNear(Window* other) {
  NSWindow* near = other->impl_->window;
  [impl_->window setFrame:near.frame display:NO];
  [impl_->window
      cascadeTopLeftFromPoint:[impl_->window
                                  cascadeTopLeftFromPoint:NSMakePoint(
                                                              NSMinX(near.frame),
                                                              NSMaxY(near.frame))]];
}

void Window::Show() {
  NSColor* color = [impl_->window.backgroundColor
      colorUsingColorSpace:NSColorSpace.sRGBColorSpace];
  impl_->shown_rgb = uint32_t(std::lround(color.redComponent * 255)) << 16 |
                     uint32_t(std::lround(color.greenComponent * 255)) << 8 |
                     uint32_t(std::lround(color.blueComponent * 255));
  [impl_->window makeKeyAndOrderFront:nil];
  [NSApp activateIgnoringOtherApps:YES];
}

void Window::Close() {
  [impl_->window close];
}

void Window::SetTitle(const std::u16string& title) {
  impl_->window.title = base::SysUTF16ToNSString(title);
}

void Window::ShareFile(const std::string& path, const gfx::RectF& anchor) {
  NSURL* url = [NSURL fileURLWithPath:base::SysUTF8ToNSString(path)];
  impl_->share_picker = [[NSSharingServicePicker alloc] initWithItems:@[ url ]];
  // Shell coordinates measure y from the top; the container's from the bottom.
  NSRect rect = NSMakeRect(anchor.x(),
                           impl_->container.bounds.size.height - anchor.bottom(),
                           anchor.width(), anchor.height());
  [impl_->share_picker showRelativeToRect:rect
                                   ofView:impl_->container
                            preferredEdge:NSRectEdgeMinY];
}

void Window::ShareText(const std::string& text) {}

void CopyImageFile(const std::string& path) {}

void Window::SetShellView(gfx::NativeView view) {
  NSView* shell = view.GetNativeNSView();
  shell.frame = impl_->container.bounds;
  shell.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
  impl_->container.shellView = shell;
  [impl_->container addSubview:shell];
  // The shell's view is content's, as each page's is, so they all take the same types.
  [impl_->container.dropView registerForDraggedTypes:shell.registeredDraggedTypes];
  [impl_->container addSubview:impl_->container.dropView];
  impl_->Outline();
}

// A page's view joins the holder the first time the window shows it, and moves here
// from another window's holder by the same addSubview:. The holder moves them as the window
// is resized (PBPagesView).
void Window::SetPages(const std::vector<Page>& pages) {
  NSView* holder = impl_->container.pages;
  const CGFloat height = holder.bounds.size.height;
  NSMutableSet<NSView*>* shown = [NSMutableSet set];
  // The new ones first, so the window is never empty between the two.
  for (const Page& p : pages) {
    NSView* page = p.contents->GetNativeView().GetNativeNSView();
    if (page.superview != holder) {
      page.autoresizingMask = NSViewNotSizable;
      [holder addSubview:page];
      impl_->PaintUnder(page);
    }
    page.frame = NSMakeRect(std::round(p.rect.x()),
                            std::round(height - p.rect.y() - p.rect.height()),
                            std::round(p.rect.width()), std::round(p.rect.height()));
    page.hidden = NO;
    [shown addObject:page];
  }
  for (NSView* other in holder.subviews) {
    if (![shown containsObject:other]) {
      other.hidden = YES;
    }
  }
  if (impl_->outline) {
    impl_->outlines.pages.clear();
    for (const Page& p : pages) {
      impl_->outlines.pages.emplace_back(p.tab, p.rect);
    }
    impl_->Outline();
  }
}

// Core Animation fades the holder in over 100ms, as the shell's own UI comes in, which
// also covers the frame or so the shell's frame may take to reach the screen after it.
void Window::ShowPages() {
  NSView* pages = impl_->container.pages;
  pages.alphaValue = 1;
  CABasicAnimation* fade = [CABasicAnimation animationWithKeyPath:@"opacity"];
  fade.fromValue = @0;
  fade.duration = 0.1;
  [pages.layer addAnimation:fade forKey:@"opacity"];
  timeline::Mark("window.pages_shown");
}

void Window::HidePages() {
  NSView* pages = impl_->container.pages;
  [pages.layer removeAnimationForKey:@"opacity"];
  pages.alphaValue = 0;
}

void Window::RemovePageView(gfx::NativeView view) {
  [view.GetNativeNSView() removeFromSuperview];
}

#if BUILDFLAG(PB_EXTENSIONS)
// The popup's view sits in a holder that rounds its corners and draws a hairline
// around it, as the system's own popovers have. The holder goes over everything.
void Window::SetPopupView(gfx::NativeView view,
                          const gfx::RectF& anchor,
                          const gfx::Size& size) {
  PBContainerView* container = impl_->container;
  NSView* contents = view.GetNativeNSView();
  if (!container.popupView) {
    NSView* holder = [[NSView alloc] initWithFrame:NSZeroRect];
    holder.wantsLayer = YES;
    holder.layer.cornerRadius = 8;
    holder.layer.masksToBounds = YES;
    holder.layer.borderWidth = 1;
    holder.layer.borderColor = NSColor.separatorColor.CGColor;
    contents.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    [holder addSubview:contents];
    container.popupView = holder;
    [container addSubview:holder];
    [container addSubview:container.dropView];
  }
  // Under the anchor with a 4 point gap, right edges together, inside the window.
  const NSRect bounds = container.bounds;
  const CGFloat x =
      std::clamp<CGFloat>(anchor.right() - size.width(), 0,
                          std::max<CGFloat>(0, bounds.size.width - size.width()));
  const CGFloat top = anchor.bottom() + 4;
  container.popupView.frame = NSMakeRect(
      x, bounds.size.height - top - size.height(), size.width(), size.height());
  contents.frame = container.popupView.bounds;
  impl_->Outline();
}

void Window::RemovePopupView(gfx::NativeView view) {
  [view.GetNativeNSView() removeFromSuperview];
  [impl_->container.popupView removeFromSuperview];
  impl_->container.popupView = nil;
}

gfx::RectF Window::popup_bounds() const {
  NSView* popup = impl_->container.popupView;
  if (!popup) {
    return gfx::RectF();
  }
  const NSRect f = popup.frame;
  return gfx::RectF(f.origin.x,
                    impl_->container.bounds.size.height - NSMaxY(f),
                    f.size.width, f.size.height);
}
#endif

void Window::NoteClick(const gfx::PointF& in_window, base::TimeTicks made) {
  PBContainerView* container = impl_->container;
  NSView* hit = [container hitTest:NSMakePoint(in_window.x(), in_window.y())];
  if (hit && [hit isDescendantOf:container.shellView]) {
    timeline::Input("input.click", made);
  }
}

bool Window::SetLayout(Layout layout) {
  if (impl_->outline) {
    impl_->outlines.regions = layout.regions;
    impl_->outlines.frame_width = layout.frame_width;
    impl_->Outline();
  }
  [impl_->container setRegions:std::move(layout.regions)];

  if (layout.frame_rgb != impl_->frame_rgb ||
      layout.frame_rgb_dark != impl_->frame_rgb_dark ||
      layout.frame_width != impl_->frame_width ||
      layout.page_rgb != impl_->page_rgb ||
      layout.page_rgb_dark != impl_->page_rgb_dark) {
    impl_->frame_rgb = layout.frame_rgb;
    impl_->frame_rgb_dark = layout.frame_rgb_dark;
    impl_->frame_width = layout.frame_width;
    impl_->page_rgb = layout.page_rgb;
    impl_->page_rgb_dark = layout.page_rgb_dark;
    impl_->PaintFrame();
  }

  // The window's own appearance only: NSApp's would change what pages see as the
  // system's light or dark too. The frame follows it, as onAppearance repaints it.
  if (layout.theme != impl_->theme) {
    impl_->theme = layout.theme;
    impl_->window.appearance =
        layout.theme == 1   ? [NSAppearance appearanceNamed:NSAppearanceNameAqua]
        : layout.theme == 2 ? [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua]
                            : nil;
    impl_->PaintFrame();
  }

  const NSSize size = impl_->container.bounds.size;
  if (std::round(layout.viewport.width()) != std::round(size.width) ||
      std::round(layout.viewport.height()) != std::round(size.height)) {
    impl_->ignored_stale_bounds++;
    return false;
  }
  return true;
}

void Window::ListenForState(
    base::RepeatingCallback<void(const State&)> on_change) {
  impl_->on_state = std::move(on_change);
  impl_->last_state = {.corner_radius = -1};  // So the first report always goes.
  impl_->delegate.onStateMayHaveChanged = base::BindRepeating(
      [](Impl* impl) { impl->ReportState(); }, impl_.get());
  impl_->ReportState();
}

void Window::Zoom() {
  [impl_->window performZoom:nil];
}

void Window::SetSystemBarsHidden(bool hidden) {}

void Window::ToggleFullScreen() {
  [impl_->window toggleFullScreen:nil];
}

// static
bool Window::HandleUnhandledKey(const input::NativeWebKeyboardEvent& event) {
  NSEvent* ns_event = event.os_event.Get();
  if (ns_event.type != NSEventTypeKeyDown) {
    return false;
  }
  // Only a key with Command or Control is the menus' to take, as AppKit itself offers them
  // no other (Chromium's EventUsesPerformKeyEquivalent says the same). macOS adds items of
  // its own to Edit, and its Start Dictation's key is a bare d: offered a plain d typed in
  // a page, the menu bar ran it, and macOS 26.7.3 crashed inside it.
  if (!(ns_event.modifierFlags &
        (NSEventModifierFlagCommand | NSEventModifierFlagControl))) {
    return false;
  }
  return [NSApp.mainMenu performKeyEquivalent:ns_event];
}

gfx::Rect Window::GetBounds() const {
  return gfx::ScreenRectFromNSRect(impl_->window.frame);
}

void Window::SetBounds(const gfx::Rect& bounds) {
  [impl_->window setFrame:gfx::ScreenRectToNSRect(bounds) display:YES];
}

bool Window::IsMinimized() const {
  return impl_->window.miniaturized;
}

bool Window::IsMaximized() const {
  return impl_->window.zoomed;
}

bool Window::IsFullscreen() const {
  return (impl_->window.styleMask & NSWindowStyleMaskFullScreen) != 0;
}

void Window::Minimize() {
  [impl_->window performMiniaturize:nil];
}

void Window::BringToFront() {
  [impl_->window deminiaturize:nil];
  [impl_->window makeKeyAndOrderFront:nil];
  [NSApp activateIgnoringOtherApps:YES];
}

void Window::Maximize() {
  if (!impl_->window.zoomed) {
    [impl_->window performZoom:nil];
  }
}

void Window::SetFullscreen(bool fullscreen) {
  if (IsFullscreen() != fullscreen) {
    [impl_->window toggleFullScreen:nil];
  }
}

void Window::SetMode(int mode) {
  NSWindow* window = impl_->window;
  if (IsFullscreen() && mode != PB_WINDOW_IN_FULL_SCREEN) {
    impl_->after_full_screen = mode;
    [window toggleFullScreen:nil];
    return;
  }
  switch (mode) {
    case PB_WINDOW_NORMAL:
      Restore();
      break;
    case PB_WINDOW_MINIMISED:
      [window miniaturize:nil];
      break;
    case PB_WINDOW_ZOOMED:
      [window deminiaturize:nil];
      Maximize();
      break;
    case PB_WINDOW_IN_FULL_SCREEN:
      [window deminiaturize:nil];
      SetFullscreen(true);
      break;
  }
}

void Window::Restore() {
  SetFullscreen(false);
  [impl_->window deminiaturize:nil];
  if (impl_->window.zoomed) {
    [impl_->window performZoom:nil];
  }
}

void Window::ForceKeyForDriver(bool key) {
  impl_->window.forceKeyForDriver = key;
  if (!key) {
    return;
  }
  NSNotificationCenter* center = NSNotificationCenter.defaultCenter;
  [center postNotificationName:NSWindowDidBecomeMainNotification
                        object:impl_->window];
  [center postNotificationName:NSWindowDidBecomeKeyNotification
                        object:impl_->window];
}

gfx::NativeWindow Window::native_window() const {
  return gfx::NativeWindow(impl_->window);
}

bool Window::MovesFromApp(const gfx::PointF& in_window) const {
  return [impl_->window movesFromAppAt:NSMakePoint(in_window.x(), in_window.y())];
}

size_t Window::ignored_stale_bounds() const {
  return impl_->ignored_stale_bounds;
}

std::vector<Window::Region> Window::regions() const {
  return [impl_->container regions];
}

uint32_t Window::shown_rgb() const {
  return impl_->shown_rgb;
}

}  // namespace project_b
