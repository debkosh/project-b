#include "project_b/engine/browser/video_window.h"

#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>

#include <algorithm>
#include <cmath>
#include <memory>
#include <optional>

#include "base/memory/raw_ptr.h"
#include "base/strings/sys_string_conversions.h"
#include "base/time/time.h"
#include "components/viz/common/surfaces/surface_id.h"
#include "content/public/browser/context_factory.h"
#include "content/public/browser/immersive_playback_options.h"
#include "content/public/browser/overlay_window.h"
#include "content/public/browser/video_picture_in_picture_window_controller.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_observer.h"
#include "services/media_session/public/cpp/media_position.h"
#include "third_party/skia/include/core/SkColor.h"
#include "ui/accelerated_widget_mac/accelerated_widget_mac.h"
#include "ui/accelerated_widget_mac/display_ca_layer_tree.h"
#include "ui/base/cocoa/cursor_utils.h"
#include "ui/base/cursor/cursor.h"
#include "ui/base/cursor/mojom/cursor_type.mojom-shared.h"
#include "ui/compositor/compositor.h"
#include "ui/compositor/layer_surface.h"
#include "ui/compositor/recyclable_compositor_mac.h"
#include "ui/display/display.h"
#include "ui/display/screen.h"
#include "ui/gfx/geometry/dip_util.h"
#include "ui/gfx/geometry/size_conversions.h"
#include "ui/gfx/mac/coordinate_conversion.h"

// The Mac's floating video: an NSPanel over every app's windows and on every desktop, which
// never takes the keyboard from the page being read. The video is the page's own surface,
// drawn by a compositor of the panel's, as content's unbounded_surface_window_mac.mm draws
// its own. The buttons are AppKit's and show while the pointer is over the panel.

namespace {
constexpr CGFloat kMargin = 16;
constexpr CGFloat kFirstWidth = 400;
constexpr CGFloat kMinWidth = 240;
// Where a press resizes the window: this far in from an edge, and from both edges at a corner.
constexpr CGFloat kEdge = 6;
constexpr CGFloat kCorner = 16;
// The shade behind the controls: light over the whole video, and dark over the rows they are
// in at the top and bottom, then fading. White under both dark parts comes to #737373, on
// which white words have 4.7 to 1.
constexpr CGFloat kShade = 0.12;
constexpr CGFloat kRowShade = 0.489;
constexpr CGFloat kRow = 44;
constexpr CGFloat kFade = 40;
// In a window too short for both rows to fade, one even shade as dark as theirs: a paler
// stripe left between them looks like a fault in the video.
constexpr CGFloat kEvenShade = 0.55;
constexpr CGFloat kButton = 28;
constexpr CGFloat kBigButton = 48;
// Under this there is no room for the time played beside mute.
constexpr CGFloat kTimeWidth = 300;
// How far a step on the line goes, for VoiceOver.
constexpr double kStepSeconds = 5;

// Back to Tab: a window, and an arrow into it from a small filled box at its bottom right.
NSImage* BackToTabImage() {
  NSImage* image = [NSImage imageWithSize:NSMakeSize(18, 18)
                                  flipped:YES
                           drawingHandler:^BOOL(NSRect) {
                             NSAffineTransform* scale = [NSAffineTransform transform];
                             [scale scaleBy:18.0 / 16];
                             [scale concat];
                             [NSColor.blackColor set];
                             NSBezierPath* line = [NSBezierPath bezierPath];
                             line.lineWidth = 1.4;
                             line.lineCapStyle = NSLineCapStyleRound;
                             line.lineJoinStyle = NSLineJoinStyleRound;
                             [line moveToPoint:NSMakePoint(7, 13)];
                             [line lineToPoint:NSMakePoint(3.5, 13)];
                             [line curveToPoint:NSMakePoint(2, 11.5)
                                  controlPoint1:NSMakePoint(2.7, 13)
                                  controlPoint2:NSMakePoint(2, 12.3)];
                             [line lineToPoint:NSMakePoint(2, 4.5)];
                             [line curveToPoint:NSMakePoint(3.5, 3)
                                  controlPoint1:NSMakePoint(2, 3.7)
                                  controlPoint2:NSMakePoint(2.7, 3)];
                             [line lineToPoint:NSMakePoint(12.5, 3)];
                             [line curveToPoint:NSMakePoint(14, 4.5)
                                  controlPoint1:NSMakePoint(13.3, 3)
                                  controlPoint2:NSMakePoint(14, 3.7)];
                             [line lineToPoint:NSMakePoint(14, 7.5)];
                             [line moveToPoint:NSMakePoint(8.3, 8.8)];
                             [line lineToPoint:NSMakePoint(5, 5.5)];
                             [line moveToPoint:NSMakePoint(5, 8.2)];
                             [line lineToPoint:NSMakePoint(5, 5.5)];
                             [line lineToPoint:NSMakePoint(7.7, 5.5)];
                             [line stroke];
                             [[NSBezierPath bezierPathWithRoundedRect:NSMakeRect(9.3, 9.8, 5, 3.6)
                                                              xRadius:0.8
                                                              yRadius:0.8] fill];
                             return YES;
                           }];
  [image setTemplate:YES];
  return image;
}

// A time as a video's: 1:24, or 1:02:03 from an hour on.
NSString* Clock(double seconds) {
  const long all = std::max(0L, static_cast<long>(seconds));
  if (all >= 3600) {
    return [NSString stringWithFormat:@"%ld:%02ld:%02ld", all / 3600, all / 60 % 60, all % 60];
  }
  return [NSString stringWithFormat:@"%ld:%02ld", all / 60, all % 60];
}
}  // namespace

@interface PBVideoPanel : NSPanel
@end

@implementation PBVideoPanel
- (BOOL)canBecomeKeyWindow {
  return NO;
}
- (BOOL)canBecomeMainWindow {
  return NO;
}
@end

@interface PBVideoView : NSView
@property(nonatomic, copy) void (^onPointer)(BOOL inside);
@end

@implementation PBVideoView
@synthesize onPointer = _onPointer;
- (void)updateTrackingAreas {
  [super updateTrackingAreas];
  for (NSTrackingArea* area in [self.trackingAreas copy]) {
    [self removeTrackingArea:area];
  }
  [self addTrackingArea:[[NSTrackingArea alloc]
                            initWithRect:NSZeroRect
                                 options:NSTrackingMouseEnteredAndExited |
                                         NSTrackingActiveAlways |
                                         NSTrackingInVisibleRect
                                   owner:self
                                userInfo:nil]];
}
- (void)mouseEntered:(NSEvent*)event {
  if (self.onPointer) {
    self.onPointer(YES);
  }
}
- (void)mouseExited:(NSEvent*)event {
  if (self.onPointer) {
    self.onPointer(NO);
  }
}
- (BOOL)acceptsFirstMouse:(NSEvent*)event {
  return YES;
}
// A press where no control is moves the window: the controls' own view passes it here.
- (void)mouseDown:(NSEvent*)event {
  [self.window performWindowDragWithEvent:event];
}
@end

// A round button over the video, which takes its press while another app is in front.
@interface PBVideoButton : NSButton
@property(nonatomic, copy) void (^onPress)(void);
@end

@implementation PBVideoButton
@synthesize onPress = _onPress;
- (instancetype)initWithSize:(CGFloat)size {
  if ((self = [super initWithFrame:NSMakeRect(0, 0, size, size)])) {
    self.bordered = NO;
    self.imagePosition = NSImageOnly;
    self.wantsLayer = YES;
    self.contentTintColor = NSColor.whiteColor;
    self.target = self;
    self.action = @selector(pressed:);
    // The big one is on a disc, whose thin ring shows it over a dark video.
    const BOOL big = size == kBigButton;
    self.symbolConfiguration =
        [NSImageSymbolConfiguration configurationWithPointSize:big ? 20 : 14
                                                        weight:NSFontWeightMedium];
    if (big) {
      self.layer.cornerRadius = size / 2;
      self.layer.backgroundColor = [NSColor colorWithWhite:0 alpha:0.42].CGColor;
      self.layer.borderColor = [NSColor colorWithWhite:1 alpha:0.3].CGColor;
      self.layer.borderWidth = 1;
    }
  }
  return self;
}
- (void)setImage:(NSImage*)image label:(NSString*)label {
  self.image = image;
  self.toolTip = label;
  self.accessibilityLabel = label;
}
- (void)setSymbol:(NSString*)symbol label:(NSString*)label {
  [self setImage:[NSImage imageWithSystemSymbolName:symbol accessibilityDescription:label]
           label:label];
}
- (void)pressed:(id)sender {
  if (self.onPress) {
    self.onPress();
  }
}
- (BOOL)acceptsFirstMouse:(NSEvent*)event {
  return YES;
}
- (BOOL)mouseDownCanMoveWindow {
  return NO;
}
@end

// How far the video has played, 3px high in a taller target: a press or a drag on it goes there.
@interface PBVideoLine : NSView
@property(nonatomic) double played;    // 0 to 1.
@property(nonatomic) double duration;  // Seconds.
@property(nonatomic, copy) void (^onSeek)(double played);
@end

@implementation PBVideoLine
@synthesize played = _played;
@synthesize duration = _duration;
@synthesize onSeek = _onSeek;
- (void)setPlayed:(double)played {
  _played = std::clamp(played, 0.0, 1.0);
  self.needsDisplay = YES;
}
- (void)drawRect:(NSRect)dirty {
  const CGFloat knob = 5;
  const CGFloat width = NSWidth(self.bounds) - 2 * knob;
  const CGFloat middle = NSMidY(self.bounds);
  const CGFloat at = knob + width * self.played;
  NSRect line = NSMakeRect(knob, middle - 1.5, width, 3);
  [[NSColor colorWithWhite:1 alpha:0.35] set];
  [[NSBezierPath bezierPathWithRoundedRect:line xRadius:1.5 yRadius:1.5] fill];
  line.size.width = at - knob;
  [NSColor.whiteColor set];
  [[NSBezierPath bezierPathWithRoundedRect:line xRadius:1.5 yRadius:1.5] fill];
  [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(at - knob, middle - knob, 2 * knob,
                                                     2 * knob)] fill];
}
- (void)seekTo:(double)played {
  self.played = played;
  if (self.onSeek) {
    self.onSeek(self.played);
  }
}
- (void)seekWith:(NSEvent*)event {
  const NSPoint p = [self convertPoint:event.locationInWindow fromView:nil];
  [self seekTo:(p.x - 5) / std::max(1.0, NSWidth(self.bounds) - 10)];
}
- (void)mouseDown:(NSEvent*)event {
  [self seekWith:event];
}
- (void)mouseDragged:(NSEvent*)event {
  [self seekWith:event];
}
- (BOOL)acceptsFirstMouse:(NSEvent*)event {
  return YES;
}
- (BOOL)mouseDownCanMoveWindow {
  return NO;
}
- (BOOL)isAccessibilityElement {
  return YES;
}
- (NSAccessibilityRole)accessibilityRole {
  return NSAccessibilitySliderRole;
}
- (NSString*)accessibilityLabel {
  return @"Time played";
}
- (id)accessibilityValue {
  return [NSString stringWithFormat:@"%@ of %@", Clock(self.played * self.duration),
                                    Clock(self.duration)];
}
- (BOOL)accessibilityPerformIncrement {
  [self seekTo:self.played + kStepSeconds / std::max(1.0, self.duration)];
  return YES;
}
- (BOOL)accessibilityPerformDecrement {
  [self seekTo:self.played - kStepSeconds / std::max(1.0, self.duration)];
  return YES;
}
@end

// The controls' own view, with their shade.
@interface PBVideoControls : NSView
@end

@implementation PBVideoControls {
  CAGradientLayer* __strong _top;
  CAGradientLayer* __strong _bottom;
}
- (instancetype)initWithFrame:(NSRect)frame {
  if ((self = [super initWithFrame:frame])) {
    self.wantsLayer = YES;
    _bottom = [self rowFrom:0 to:1];
    _top = [self rowFrom:1 to:0];
    [self placeRows];
  }
  return self;
}
// The shade of a row of controls, from its edge of the window, at start, inwards.
- (CAGradientLayer*)rowFrom:(CGFloat)start to:(CGFloat)end {
  CAGradientLayer* row = [CAGradientLayer layer];
  id dark = (id)[NSColor colorWithWhite:0 alpha:kRowShade].CGColor;
  row.colors = @[ dark, dark, (id)[NSColor colorWithWhite:0 alpha:0].CGColor ];
  row.locations = @[ @0, @(kRow / (kRow + kFade)), @1 ];
  row.startPoint = CGPointMake(0.5, start);
  row.endPoint = CGPointMake(0.5, end);
  row.zPosition = -1;  // Under the controls.
  [self.layer addSublayer:row];
  return row;
}
- (void)placeRows {
  [CATransaction begin];
  CATransaction.disableActions = YES;
  const CGFloat height = kRow + kFade;
  const bool even = NSHeight(self.bounds) < 2 * height;
  self.layer.backgroundColor =
      [NSColor colorWithWhite:0 alpha:even ? kEvenShade : kShade].CGColor;
  _top.hidden = even;
  _bottom.hidden = even;
  _bottom.frame = CGRectMake(0, 0, NSWidth(self.bounds), height);
  _top.frame = CGRectMake(0, NSHeight(self.bounds) - height, NSWidth(self.bounds), height);
  [CATransaction commit];
}
- (void)setFrameSize:(NSSize)size {
  [super setFrameSize:size];
  [self placeRows];
}
- (BOOL)acceptsFirstMouse:(NSEvent*)event {
  return YES;
}
@end

// The window's edges, over everything in it: a drag on one resizes the window, keeping the
// video's shape. A window with no title bar has edges of macOS's a point wide, which nobody
// hits on purpose. The line to drag wins where the two meet.
@interface PBVideoEdges : NSView
@property(nonatomic, weak) NSView* line;
@end

@implementation PBVideoEdges {
  NSRect _from;
  NSPoint _pressed;
  NSPoint _side;
}
@synthesize line = _line;
// Which sides p is at: x -1 for the left, 1 for the right; y -1 for the bottom, 1 for the top.
- (NSPoint)sideAt:(NSPoint)p {
  if (!NSPointInRect(p, self.bounds) ||
      (!self.line.hidden && NSPointInRect([self convertPoint:p toView:self.line], self.line.bounds))) {
    return NSZeroPoint;
  }
  const CGFloat left = p.x, right = NSWidth(self.bounds) - p.x;
  const CGFloat bottom = p.y, top = NSHeight(self.bounds) - p.y;
  const bool corner = std::min(left, right) < kCorner && std::min(bottom, top) < kCorner;
  const CGFloat reach = corner ? kCorner : kEdge;
  return NSMakePoint(left < reach ? -1 : right < reach ? 1 : 0,
                     bottom < reach ? -1 : top < reach ? 1 : 0);
}
- (NSView*)hitTest:(NSPoint)point {
  const NSPoint side = [self sideAt:[self convertPoint:point fromView:self.superview]];
  return side.x || side.y ? self : nil;
}
- (void)updateTrackingAreas {
  [super updateTrackingAreas];
  for (NSTrackingArea* area in [self.trackingAreas copy]) {
    [self removeTrackingArea:area];
  }
  [self addTrackingArea:[[NSTrackingArea alloc]
                            initWithRect:NSZeroRect
                                 options:NSTrackingMouseMoved | NSTrackingMouseEnteredAndExited |
                                         NSTrackingCursorUpdate | NSTrackingActiveAlways |
                                         NSTrackingInVisibleRect
                                   owner:self
                                userInfo:nil]];
}
- (void)showPointer:(NSEvent*)event {
  const NSPoint side = [self sideAt:[self convertPoint:event.locationInWindow fromView:nil]];
  ui::mojom::CursorType type = ui::mojom::CursorType::kPointer;
  if (side.x && side.y) {
    type = side.x == side.y ? ui::mojom::CursorType::kNorthEastSouthWestResize
                            : ui::mojom::CursorType::kNorthWestSouthEastResize;
  } else if (side.x) {
    type = ui::mojom::CursorType::kEastWestResize;
  } else if (side.y) {
    type = ui::mojom::CursorType::kNorthSouthResize;
  }
  [ui::GetNativeCursor(ui::Cursor(type)) set];
}
- (void)mouseMoved:(NSEvent*)event {
  [self showPointer:event];
}
- (void)mouseEntered:(NSEvent*)event {
  [self showPointer:event];
}
- (void)cursorUpdate:(NSEvent*)event {
  [self showPointer:event];
}
- (void)mouseExited:(NSEvent*)event {
  [NSCursor.arrowCursor set];
}
- (void)mouseDown:(NSEvent*)event {
  _from = self.window.frame;
  _pressed = NSEvent.mouseLocation;
  _side = [self sideAt:[self convertPoint:event.locationInWindow fromView:nil]];
}
- (void)mouseDragged:(NSEvent*)event {
  const NSPoint now = NSEvent.mouseLocation;
  const NSSize ratio = self.window.contentAspectRatio;
  const CGFloat shape = ratio.width > 0 ? ratio.height / ratio.width : 9.0 / 16;
  const CGFloat wider = _side.x * (now.x - _pressed.x);
  const CGFloat taller = _side.y * (now.y - _pressed.y) / shape;
  // At a corner, whichever way the drag went further.
  const CGFloat more = std::abs(wider) > std::abs(taller) ? wider : taller;
  const NSSize room = (self.window.screen ?: NSScreen.mainScreen).visibleFrame.size;
  const CGFloat most = std::max(kMinWidth, std::min(room.width, room.height / shape));
  const CGFloat width = std::round(std::clamp(NSWidth(_from) + more, kMinWidth, most));
  NSRect frame = NSMakeRect(NSMinX(_from), NSMinY(_from), width, std::round(width * shape));
  // The side across from the dragged one stays; with neither dragged, the right and bottom.
  if (_side.x <= 0) {
    frame.origin.x = NSMaxX(_from) - NSWidth(frame);
  }
  if (_side.y < 0) {
    frame.origin.y = NSMaxY(_from) - NSHeight(frame);
  }
  [self.window setFrame:frame display:YES];
}
- (BOOL)acceptsFirstMouse:(NSEvent*)event {
  return YES;
}
- (BOOL)isAccessibilityElement {
  return NO;
}
@end

@interface PBVideoPanelDelegate : NSObject <NSWindowDelegate>
@property(nonatomic, copy) void (^onChange)(void);
@end

@implementation PBVideoPanelDelegate
@synthesize onChange = _onChange;
- (void)windowDidResize:(NSNotification*)note {
  if (self.onChange) {
    self.onChange();
  }
}
- (void)windowDidChangeBackingProperties:(NSNotification*)note {
  if (self.onChange) {
    self.onChange();
  }
}
- (void)windowDidChangeScreen:(NSNotification*)note {
  if (self.onChange) {
    self.onChange();
  }
}
@end

namespace project_b {

namespace {

class VideoWindowMac : public content::VideoOverlayWindow,
                       public content::WebContentsObserver,
                       public ui::AcceleratedWidgetMacNSView {
 public:
  explicit VideoWindowMac(content::VideoPictureInPictureWindowController* controller)
      : content::WebContentsObserver(controller->GetWebContents()), controller_(controller) {
    panel_ = [[PBVideoPanel alloc]
        initWithContentRect:NSMakeRect(0, 0, kFirstWidth, kFirstWidth * 9 / 16)
                  styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
                    backing:NSBackingStoreBuffered
                      defer:NO];
    panel_.releasedWhenClosed = NO;
    panel_.hidesOnDeactivate = NO;
    panel_.level = NSFloatingWindowLevel;
    panel_.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces |
                                NSWindowCollectionBehaviorFullScreenAuxiliary;
    panel_.opaque = NO;
    panel_.backgroundColor = NSColor.clearColor;
    panel_.hasShadow = YES;
    panel_.title = @"Video";

    view_ = [[PBVideoView alloc] initWithFrame:panel_.contentView.bounds];
    CALayer* background = [CALayer layer];
    background.backgroundColor = NSColor.blackColor.CGColor;
    background.cornerRadius = 10;
    // The video's layers go into the view's own layer, under the buttons', before the view
    // sizes it: the tree's layer is upside down and grows with the one it is in, and in one
    // with no height the video hangs below the window.
    layer_tree_ = std::make_unique<ui::DisplayCALayerTree>(background);
    view_.layer = background;
    view_.wantsLayer = YES;
    // The view's own word for its layer's masksToBounds, off since macOS 14: without it the
    // video and the shade over it have square corners.
    view_.clipsToBounds = YES;
    panel_.contentView = view_;

    compositor_ = std::make_unique<ui::RecyclableCompositorMac>(content::GetContextFactory());
    video_ = std::make_unique<ui::LayerSurface>();
    video_->SetName("ProjectBVideoWindow");
    video_->SetFallbackBackgroundColor(SkColors::kBlack);
    compositor_->compositor()->SetRootLayer(video_.get());
    compositor_->compositor()->SetBackgroundColor(SK_ColorBLACK);
    compositor_->widget()->SetNSView(this);

    AddButtons();

    delegate_ = [[PBVideoPanelDelegate alloc] init];
    delegate_.onChange = ^{
      Resized();
    };
    panel_.delegate = delegate_;
  }

  ~VideoWindowMac() override {
    delegate_.onChange = nil;
    panel_.delegate = nil;
    view_.onPointer = nil;
    close_.onPress = nil;
    back_.onPress = nil;
    play_.onPress = nil;
    mute_.onPress = nil;
    line_.onSeek = nil;
    [ticks_ invalidate];
    DropSurface();
    compositor_->widget()->ResetNSView();
    compositor_->compositor()->SetRootLayer(nullptr);
    compositor_.reset();
    layer_tree_.reset();
    [panel_ orderOut:nil];
    [panel_ close];
  }

  // content::VideoOverlayWindow:
  bool IsActive() const override { return false; }
  void Close() override {
    [panel_ orderOut:nil];
    controller_->OnWindowDestroyed(/*should_pause_video=*/true);
    // Deleted by the controller.
  }
  void ShowInactive() override {
    if (!placed_) {
      Place();
    }
    [panel_ orderFrontRegardless];
    Resized();
    compositor_->Unsuspend();
  }
  void Hide() override {
    [panel_ orderOut:nil];
    compositor_->Suspend();
    DropSurface();
  }
  bool IsVisible() const override { return panel_.visible; }
  gfx::Rect GetBounds() override { return gfx::ScreenRectFromNSRect(panel_.frame); }
  void UpdateNaturalSize(const gfx::Size& natural_size) override {
    if (natural_size.IsEmpty() || natural_size == natural_size_) {
      return;
    }
    natural_size_ = natural_size;
    const CGFloat shape = CGFloat(natural_size.height()) / natural_size.width();
    panel_.contentAspectRatio = NSMakeSize(natural_size.width(), natural_size.height());
    panel_.contentMinSize = NSMakeSize(kMinWidth, kMinWidth * shape);
    // Keeps the corner it stands in, the bottom right.
    NSRect frame = panel_.frame;
    const CGFloat right = NSMaxX(frame);
    frame.size = NSMakeSize(NSWidth(frame), NSWidth(frame) * shape);
    frame.origin.x = right - NSWidth(frame);
    [panel_ setFrame:frame display:YES];
  }
  void SetPlaybackState(PlaybackState state) override {
    switch (state) {
      case kPlaying:
        [play_ setSymbol:@"pause" label:@"Pause"];
        break;
      case kPaused:
        [play_ setSymbol:@"play" label:@"Play"];
        break;
      case kEndOfVideo:
        [play_ setSymbol:@"arrow.counterclockwise" label:@"Play again"];
        break;
    }
  }
  void SetPlayPauseButtonVisibility(bool visible) override { play_.hidden = !visible; }
  void SetMediaMuted(bool muted) override {
    video_muted_ = muted;
    ShowMute();
  }
  void SetSurfaceId(const viz::SurfaceId& surface_id) override {
    DropSurface();
    surface_id_ = surface_id;
    compositor_->compositor()->AddChildFrameSink(surface_id.frame_sink_id());
    ShowSurface();
  }
  void SetMediaPosition(const media_session::MediaPosition& position) override {
    position_ = position;
    ShowTime();
  }
  void SetSourceTitle(const std::u16string& title) override {
    panel_.title = base::SysUTF16ToNSString(title);
  }
  // Not drawn: the agreed window has no buttons for these.
  void SetSkipAdButtonVisibility(bool visible) override {}
  void SetNextTrackButtonVisibility(bool visible) override {}
  void SetPreviousTrackButtonVisibility(bool visible) override {}
  void SetHidePictureInPictureButtonVisibility(bool visible) override {}
  void SetMicrophoneMuted(bool muted) override {}
  void SetCameraState(bool turned_on) override {}
  void SetToggleMicrophoneButtonVisibility(bool visible) override {}
  void SetToggleCameraButtonVisibility(bool visible) override {}
  void SetHangUpButtonVisibility(bool visible) override {}
  void SetNextSlideButtonVisibility(bool visible) override {}
  void SetPreviousSlideButtonVisibility(bool visible) override {}
  void SetFaviconImages(const std::vector<media_session::MediaImage>& images) override {}
  void SetPlaybackControlsVisibility(bool visible) override {}
  void SetImmersiveVideoOptions(const content::ImmersiveOptions& options) override {}

  // content::WebContentsObserver:
  void DidUpdateAudioMutingState(bool muted) override { ShowMute(); }

  // ui::AcceleratedWidgetMacNSView:
  void AcceleratedWidgetCALayerParamsUpdated(gfx::CALayerParams params) override {
    layer_tree_->UpdateCALayerTree(std::move(params));
  }

 private:
  PBVideoButton* Add(CGFloat size, NSPoint origin, NSUInteger mask) {
    PBVideoButton* button = [[PBVideoButton alloc] initWithSize:size];
    button.frameOrigin = origin;
    button.autoresizingMask = mask;
    [controls_ addSubview:button];
    return button;
  }

  void AddButtons() {
    const NSRect all = view_.bounds;
    controls_ = [[PBVideoControls alloc] initWithFrame:all];
    controls_.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    controls_.alphaValue = 0;
    [view_ addSubview:controls_];
    const CGFloat top = NSHeight(all) - kButton - 8;
    const CGFloat right = NSWidth(all) - kButton - 8;
    close_ = Add(kButton, NSMakePoint(8, top), NSViewMaxXMargin | NSViewMinYMargin);
    [close_ setSymbol:@"xmark" label:@"Close"];
    back_ = Add(kButton, NSMakePoint(right, top), NSViewMinXMargin | NSViewMinYMargin);
    [back_ setImage:BackToTabImage() label:@"Back to Tab"];
    play_ = Add(kBigButton,
                NSMakePoint((NSWidth(all) - kBigButton) / 2, (NSHeight(all) - kBigButton) / 2),
                NSViewMinXMargin | NSViewMaxXMargin | NSViewMinYMargin | NSViewMaxYMargin);
    [play_ setSymbol:@"pause" label:@"Pause"];
    mute_ = Add(kButton, NSMakePoint(right, 20), NSViewMinXMargin | NSViewMaxYMargin);
    ShowMute();

    time_ = [NSTextField labelWithString:@""];
    time_.font = [NSFont monospacedDigitSystemFontOfSize:12 weight:NSFontWeightMedium];
    time_.textColor = NSColor.whiteColor;
    time_.frame = NSMakeRect(10, 26, 160, 16);
    time_.autoresizingMask = NSViewMaxXMargin | NSViewMaxYMargin;
    [controls_ addSubview:time_];
    line_ = [[PBVideoLine alloc] initWithFrame:NSMakeRect(7, kEdge, NSWidth(all) - 14, 14)];
    line_.autoresizingMask = NSViewWidthSizable | NSViewMaxYMargin;
    [controls_ addSubview:line_];
    PBVideoEdges* edges = [[PBVideoEdges alloc] initWithFrame:all];
    edges.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    edges.line = line_;
    [view_ addSubview:edges];
    ShowTime();

    close_.onPress = ^{
      // Deletes this.
      controller_->Close(/*should_pause_video=*/true);
    };
    back_.onPress = ^{
      controller_->CloseAndFocusInitiator();
    };
    play_.onPress = ^{
      controller_->TogglePlayPause();
    };
    mute_.onPress = ^{
      SetMute(!Muted());
    };
    line_.onSeek = ^(double played) {
      controller_->SeekTo(base::Seconds(played * line_.duration));
    };
    view_.onPointer = ^(BOOL inside) {
      PointerInside(inside);
    };
  }

  // The button is the tab's own mute, the one its sound mark in the shell has. A video its
  // page muted reads as muted too, and a press lets both be heard.
  bool Muted() const {
    return video_muted_ || (web_contents() && web_contents()->IsAudioMuted());
  }
  void SetMute(bool muted) {
    if (!muted && video_muted_) {
      controller_->RequestMute(false);
    }
    if (web_contents()) {
      web_contents()->SetAudioMuted(muted);
    }
  }
  void ShowMute() {
    [mute_ setSymbol:Muted() ? @"speaker.slash" : @"speaker.wave.2"
               label:Muted() ? @"Unmute" : @"Mute"];
  }

  // The buttons fade in and out, and the time runs only while they show.
  void PointerInside(bool inside) {
    [ticks_ invalidate];
    ticks_ = nil;
    if (inside) {
      ShowTime();
      ticks_ = [NSTimer timerWithTimeInterval:0.25
                                      repeats:YES
                                        block:^(NSTimer*) {
                                          ShowTime();
                                        }];
      [NSRunLoop.mainRunLoop addTimer:ticks_ forMode:NSRunLoopCommonModes];
    }
    const bool still = NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion;
    NSView* controls = controls_;
    [NSAnimationContext runAnimationGroup:^(NSAnimationContext* context) {
      context.duration = still ? 0 : 0.1;
      controls.animator.alphaValue = inside ? 1 : 0;
    }];
  }

  // The time played and the line; a live stream, which has no end, says so and has no line.
  void ShowTime() {
    const base::TimeDelta duration = position_ ? position_->duration() : base::TimeDelta();
    const bool live = duration.is_max();
    const bool timed = !live && duration.is_positive();
    line_.hidden = !timed;
    time_.hidden = !live && (!timed || NSWidth(view_.bounds) < kTimeWidth);
    if (live) {
      time_.stringValue = @"Live";
    } else if (timed) {
      const double all = duration.InSecondsF();
      const double played = position_->GetPosition().InSecondsF();
      line_.duration = all;
      line_.played = played / all;
      time_.stringValue = [NSString stringWithFormat:@"%@ / %@", Clock(played), Clock(all)];
    }
  }

  // The bottom right of the screen the app is on, clear of the Dock.
  void Place() {
    placed_ = true;
    NSScreen* screen = NSApp.mainWindow.screen ?: NSScreen.mainScreen;
    const NSRect area = screen.visibleFrame;
    [panel_ setFrameOrigin:NSMakePoint(NSMaxX(area) - NSWidth(panel_.frame) - kMargin,
                                       NSMinY(area) + kMargin)];
  }

  void Resized() {
    const gfx::Size size(NSWidth(view_.bounds), NSHeight(view_.bounds));
    if (size.IsEmpty()) {
      return;
    }
    const display::Display display =
        display::Screen::Get()->GetDisplayNearestWindow(gfx::NativeWindow(panel_));
    const float scale = display.device_scale_factor();
    compositor_->UpdateSurface(gfx::ToRoundedSize(gfx::ConvertSizeToPixels(size, scale)), scale,
                               display.GetColorSpaces(), display.id(),
                               display.display_frequency());
    video_->SetBounds(gfx::Rect(size));
    ShowSurface();
    ShowTime();
    // The page sizes the video it draws to the window.
    controller_->UpdateLayerBounds();
  }

  void ShowSurface() {
    if (surface_id_) {
      video_->SetShowSurface(*surface_id_, video_->bounds().size(),
                             cc::DeadlinePolicy::UseDefaultDeadline(),
                             /*stretch_content_to_fill_bounds=*/true);
    }
  }

  void DropSurface() {
    if (surface_id_) {
      compositor_->compositor()->RemoveChildFrameSink(surface_id_->frame_sink_id());
      surface_id_.reset();
    }
  }

  const raw_ptr<content::VideoPictureInPictureWindowController> controller_;
  PBVideoPanel* __strong panel_;
  PBVideoView* __strong view_;
  PBVideoPanelDelegate* __strong delegate_;
  PBVideoControls* __strong controls_;
  PBVideoButton* __strong close_;
  PBVideoButton* __strong back_;
  PBVideoButton* __strong play_;
  PBVideoButton* __strong mute_;
  PBVideoLine* __strong line_;
  NSTextField* __strong time_;
  NSTimer* __strong ticks_;
  std::optional<media_session::MediaPosition> position_;
  bool video_muted_ = false;
  bool placed_ = false;
  gfx::Size natural_size_;
  std::optional<viz::SurfaceId> surface_id_;
  std::unique_ptr<ui::DisplayCALayerTree> layer_tree_;
  std::unique_ptr<ui::LayerSurface> video_;
  std::unique_ptr<ui::RecyclableCompositorMac> compositor_;
};

}  // namespace

std::unique_ptr<content::VideoOverlayWindow> CreateVideoWindow(
    content::VideoPictureInPictureWindowController* controller) {
  return std::make_unique<VideoWindowMac>(controller);
}

bool PointerOverVideoWindow() {
  for (NSWindow* window in NSApp.windows) {
    if ([window isKindOfClass:[PBVideoPanel class]] && window.visible &&
        window.windowNumber == [NSWindow windowNumberAtPoint:NSEvent.mouseLocation
                                  belowWindowWithWindowNumber:0]) {
      return true;
    }
  }
  return false;
}

}  // namespace project_b
