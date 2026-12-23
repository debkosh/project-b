#include "project_b/engine/browser/video_window.h"

#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>

#include <algorithm>
#include <memory>
#include <optional>

#include "base/memory/raw_ptr.h"
#include "base/strings/sys_string_conversions.h"
#include "components/viz/common/surfaces/surface_id.h"
#include "content/public/browser/context_factory.h"
#include "content/public/browser/immersive_playback_options.h"
#include "content/public/browser/overlay_window.h"
#include "content/public/browser/video_picture_in_picture_window_controller.h"
#include "third_party/skia/include/core/SkColor.h"
#include "ui/accelerated_widget_mac/accelerated_widget_mac.h"
#include "ui/accelerated_widget_mac/display_ca_layer_tree.h"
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
constexpr CGFloat kButton = 32;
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
- (BOOL)mouseDownCanMoveWindow {
  return YES;
}
@end

// A round button over the video, which takes its press while another app is in front.
@interface PBVideoButton : NSButton
@property(nonatomic, copy) void (^onPress)(void);
@end

@implementation PBVideoButton
@synthesize onPress = _onPress;
- (instancetype)initWithSymbol:(NSString*)symbol label:(NSString*)label {
  if ((self = [super initWithFrame:NSMakeRect(0, 0, kButton, kButton)])) {
    self.bordered = NO;
    self.imagePosition = NSImageOnly;
    self.wantsLayer = YES;
    self.layer.cornerRadius = kButton / 2;
    self.layer.backgroundColor = [NSColor colorWithWhite:0 alpha:0.6].CGColor;
    self.contentTintColor = NSColor.whiteColor;
    self.target = self;
    self.action = @selector(pressed:);
    [self setSymbol:symbol label:label];
  }
  return self;
}
- (void)setSymbol:(NSString*)symbol label:(NSString*)label {
  self.image = [NSImage imageWithSystemSymbolName:symbol accessibilityDescription:label];
  self.toolTip = label;
  self.accessibilityLabel = label;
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
                       public ui::AcceleratedWidgetMacNSView {
 public:
  explicit VideoWindowMac(content::VideoPictureInPictureWindowController* controller)
      : controller_(controller) {
    panel_ = [[PBVideoPanel alloc]
        initWithContentRect:NSMakeRect(0, 0, kFirstWidth, kFirstWidth * 9 / 16)
                  styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskResizable |
                            NSWindowStyleMaskNonactivatingPanel
                    backing:NSBackingStoreBuffered
                      defer:NO];
    panel_.releasedWhenClosed = NO;
    panel_.hidesOnDeactivate = NO;
    panel_.level = NSFloatingWindowLevel;
    panel_.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces |
                                NSWindowCollectionBehaviorFullScreenAuxiliary;
    panel_.movableByWindowBackground = YES;
    panel_.opaque = NO;
    panel_.backgroundColor = NSColor.clearColor;
    panel_.hasShadow = YES;
    panel_.title = @"Video";

    view_ = [[PBVideoView alloc] initWithFrame:panel_.contentView.bounds];
    CALayer* background = [CALayer layer];
    background.backgroundColor = NSColor.blackColor.CGColor;
    background.cornerRadius = 10;
    background.masksToBounds = YES;
    view_.layer = background;
    view_.wantsLayer = YES;
    panel_.contentView = view_;

    // The video's layers go into one of their own, under the buttons'.
    CALayer* video = [CALayer layer];
    [background addSublayer:video];
    layer_tree_ = std::make_unique<ui::DisplayCALayerTree>(video);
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
        [play_ setSymbol:@"pause.fill" label:@"Pause"];
        break;
      case kPaused:
        [play_ setSymbol:@"play.fill" label:@"Play"];
        break;
      case kEndOfVideo:
        [play_ setSymbol:@"arrow.counterclockwise" label:@"Play again"];
        break;
    }
  }
  void SetPlayPauseButtonVisibility(bool visible) override { play_.hidden = !visible; }
  void SetMediaMuted(bool muted) override {
    muted_ = muted;
    [mute_ setSymbol:muted ? @"speaker.slash.fill" : @"speaker.wave.2.fill"
               label:muted ? @"Unmute" : @"Mute"];
  }
  void SetSurfaceId(const viz::SurfaceId& surface_id) override {
    DropSurface();
    surface_id_ = surface_id;
    compositor_->compositor()->AddChildFrameSink(surface_id.frame_sink_id());
    ShowSurface();
  }
  void SetSourceTitle(const std::u16string& title) override {
    panel_.title = base::SysUTF16ToNSString(title);
  }
  // Not in the spike.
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
  void SetMediaPosition(const media_session::MediaPosition& position) override {}
  void SetFaviconImages(const std::vector<media_session::MediaImage>& images) override {}
  void SetPlaybackControlsVisibility(bool visible) override {}
  void SetImmersiveVideoOptions(const content::ImmersiveOptions& options) override {}

  // ui::AcceleratedWidgetMacNSView:
  void AcceleratedWidgetCALayerParamsUpdated(gfx::CALayerParams params) override {
    layer_tree_->UpdateCALayerTree(std::move(params));
  }

 private:
  PBVideoButton* Add(NSString* symbol, NSString* label, NSRect frame, NSUInteger mask) {
    PBVideoButton* button = [[PBVideoButton alloc] initWithSymbol:symbol label:label];
    button.frame = frame;
    button.autoresizingMask = mask;
    [controls_ addSubview:button];
    return button;
  }

  void AddButtons() {
    const NSRect all = view_.bounds;
    controls_ = [[NSView alloc] initWithFrame:all];
    controls_.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    controls_.alphaValue = 0;
    [view_ addSubview:controls_];
    const CGFloat top = NSHeight(all) - kButton - 8;
    close_ = Add(@"xmark", @"Close", NSMakeRect(8, top, kButton, kButton),
                 NSViewMaxXMargin | NSViewMinYMargin);
    back_ = Add(@"arrow.up.left.square", @"Back to tab",
                NSMakeRect(NSWidth(all) - kButton - 8, top, kButton, kButton),
                NSViewMinXMargin | NSViewMinYMargin);
    play_ = Add(@"pause.fill", @"Pause",
                NSMakeRect((NSWidth(all) - kButton) / 2, (NSHeight(all) - kButton) / 2, kButton,
                           kButton),
                NSViewMinXMargin | NSViewMaxXMargin | NSViewMinYMargin | NSViewMaxYMargin);
    mute_ = Add(@"speaker.wave.2.fill", @"Mute", NSMakeRect(8, 8, kButton, kButton),
                NSViewMaxXMargin | NSViewMaxYMargin);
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
      controller_->RequestMute(!muted_);
    };
    NSView* controls = controls_;
    view_.onPointer = ^(BOOL inside) {
      controls.animator.alphaValue = inside ? 1 : 0;
    };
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
  NSView* __strong controls_;
  PBVideoButton* __strong close_;
  PBVideoButton* __strong back_;
  PBVideoButton* __strong play_;
  PBVideoButton* __strong mute_;
  bool muted_ = false;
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

}  // namespace project_b
