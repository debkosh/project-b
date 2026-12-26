#include "project_b/engine/browser/devtools_window.h"

#import <Cocoa/Cocoa.h>

#include <utility>

#include "base/strings/sys_string_conversions.h"
#include "content/public/browser/web_contents.h"
#include "project_b/engine/browser/engine.h"
#include "ui/gfx/native_ui_types.h"

@interface PBDevToolsWindowDelegate : NSObject <NSWindowDelegate>
@end

@implementation PBDevToolsWindowDelegate {
  base::OnceClosure _onClose;
}
- (instancetype)initWithOnClose:(base::OnceClosure)onClose {
  if ((self = [super init])) {
    _onClose = std::move(onClose);
  }
  return self;
}
- (void)windowWillClose:(NSNotification*)notification {
  if (_onClose) {
    std::move(_onClose).Run();
  }
}
@end

namespace project_b {

namespace {

class DevToolsFrameMac : public DevToolsFrame {
 public:
  DevToolsFrameMac(content::WebContents* screens, base::OnceClosure on_close)
      : delegate_([[PBDevToolsWindowDelegate alloc]
            initWithOnClose:std::move(on_close)]) {
    window_ = [[NSWindow alloc]
        initWithContentRect:NSMakeRect(0, 0, 1000, 700)
                  styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                            NSWindowStyleMaskMiniaturizable |
                            NSWindowStyleMaskResizable
                    backing:NSBackingStoreBuffered
                      defer:NO];
    window_.releasedWhenClosed = NO;
    window_.contentMinSize = NSMakeSize(400, 300);
    window_.delegate = delegate_;
    SetTheme(Engine::Get()->theme());
    NSView* view = screens->GetNativeView().GetNativeNSView();
    view.frame = window_.contentView.bounds;
    view.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    [window_.contentView addSubview:view];
    [window_ center];
  }

  ~DevToolsFrameMac() override {
    window_.delegate = nil;
    [window_ close];
  }

  void SetTitle(const std::u16string& title) override {
    window_.title = base::SysUTF16ToNSString(title);
  }

  // As the app's own windows have it (Window's layout).
  void SetTheme(int theme) override {
    window_.appearance =
        theme == 1   ? [NSAppearance appearanceNamed:NSAppearanceNameAqua]
        : theme == 2 ? [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua]
                     : nil;
  }

  void BringToFront() override { [window_ makeKeyAndOrderFront:nil]; }

 private:
  PBDevToolsWindowDelegate* __strong delegate_;
  NSWindow* __strong window_;
};

}  // namespace

// static
std::unique_ptr<DevToolsFrame> DevToolsFrame::Create(
    content::WebContents* screens,
    base::OnceClosure on_close) {
  return std::make_unique<DevToolsFrameMac>(screens, std::move(on_close));
}

}  // namespace project_b
