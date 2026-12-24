#include "project_b/engine/browser/mac_app.h"

#import <Cocoa/Cocoa.h>

#include <memory>
#include <optional>
#include <string>
#include <utility>

#include "base/check_op.h"
#include "base/functional/bind.h"
#include "base/json/json_reader.h"
#include "base/logging.h"
#include "base/no_destructor.h"
#include "base/json/json_writer.h"
#include "base/observer_list.h"
#include "base/strings/sys_string_conversions.h"
#include "base/time/time.h"
#include "base/values.h"
#include "content/public/browser/browser_accessibility_state.h"
#include "content/public/browser/browser_task_traits.h"
#include "content/public/browser/browser_thread.h"
#include "content/public/browser/scoped_accessibility_mode.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/timeline.h"
#include "project_b/engine/browser/window.h"
#include "ui/accessibility/ax_mode.h"
#include "ui/base/accelerators/accelerator.h"
#include "ui/events/event_constants.h"
#include "ui/events/keycodes/keyboard_code_conversion_mac.h"
#include "ui/gfx/geometry/point_f.h"

#import "base/apple/foundation_util.h"
#import "base/mac/scoped_sending_event.h"
#import "base/message_loop/message_pump_apple.h"
#import "ui/base/accelerators/platform_accelerator_cocoa.h"
#import "content/public/browser/native_event_processor_mac.h"
#import "content/public/browser/native_event_processor_observer_mac.h"

@interface PBApplication
    : NSApplication <CrAppProtocol, CrAppControlProtocol, NativeEventProcessor>
@end

namespace {

// A logout, a restart or a shutdown that waits for this app to answer. kYes is while AppKit
// hears that the app is ending.
enum class SystemQuit { kNone, kWaits, kYes };
SystemQuit g_system_quit = SystemQuit::kNone;
// PBAppDelegate heard of the quit that comes.
bool g_delegate_asked = false;

}  // namespace

@implementation PBApplication {
  base::ObserverList<content::NativeEventProcessorObserver>::Unchecked
      _observers;
  BOOL _handlingSendEvent;
  // What a screen reader needs, held while one runs, and the lighter set, held once another
  // tool has asked. Chromium builds no accessibility tree while nothing holds either.
  std::unique_ptr<content::ScopedAccessibilityMode> _forScreenReader;
  std::unique_ptr<content::ScopedAccessibilityMode> _forOtherTools;
  BOOL _voiceOverOn;
  // Asks to turn on, less those to turn off, not acted on yet.
  int _screenReaderAsks;
}

// A quit from outside the app, the Dock's Quit, logout, restart, shutdown or an
// AppleScript quit, comes here as -terminate:. AppKit's own would call exit() from
// inside the run loop, so Go never stops: the crash marker stays and the next start
// says the app crashed. It goes to Go instead, as Cmd+Q does. A logout, a restart or a
// shutdown has asked PBAppDelegate first, and comes here only once Go is ending the app.
- (void)terminate:(id)sender {
  if (g_system_quit == SystemQuit::kYes) {
    return;
  }
  project_b::Engine* engine = project_b::Engine::Get();
  if (!engine) {
    [super terminate:sender];
    return;
  }
  if (!g_delegate_asked) {
    // Another delegate took NSApp's, as the receiver of links once did.
    LOG(ERROR) << "quit: the app's delegate wasn't asked, so a logout looks "
                  "like the Dock's Quit";
  }
  g_delegate_asked = false;
  project_b::hooks::Args args;
  args.Int(0);
  project_b::hooks::Fire(PB_EVENT_QUIT_ASKED, args);
}

- (BOOL)isHandlingSendEvent {
  return _handlingSendEvent;
}

- (void)setHandlingSendEvent:(BOOL)handlingSendEvent {
  _handlingSendEvent = handlingSendEvent;
}

- (void)sendEvent:(NSEvent*)event {
  base::mac::ScopedSendingEvent sendingEventScoper;
  content::ScopedNotifyNativeEventProcessorObserver scopedObserverNotifier(
      &self->_observers, event);
  // A key press or a click goes on the timeline with the time the OS made it, before
  // anything of ours handles it. NSEvent counts its seconds on TimeTicks' clock.
  const base::TimeTicks made =
      base::TimeTicks() + base::Seconds(event.timestamp);
  project_b::Engine* engine = project_b::Engine::Get();
  if (event.type == NSEventTypeKeyDown && !event.isARepeat) {
    project_b::timeline::Input("input.key", made);
  } else if (event.type == NSEventTypeLeftMouseUp && engine) {
    for (const auto& [id, w] : engine->windows()) {
      if (event.window == w->window->native_window().GetNativeNSWindow()) {
        w->window->NoteClick(
            gfx::PointF(event.locationInWindow.x, event.locationInWindow.y),
            made);
      }
    }
  }
  [super sendEvent:event];
  // Content drops a modifier's release after a key the browser handled, so Go hears
  // about modifiers here, from the app, for actions held like the app switcher.
  if (event.type == NSEventTypeFlagsChanged) {
    project_b::ReportModifiers(event.modifierFlags);
  }
}

- (void)addNativeEventProcessorObserver:
    (content::NativeEventProcessorObserver*)observer {
  _observers.AddObserver(observer);
}

- (void)removeNativeEventProcessorObserver:
    (content::NativeEventProcessorObserver*)observer {
  _observers.RemoveObserver(observer);
}

// Content leaves turning accessibility on to the app object, and Chrome's does it in
// chrome/browser/chrome_browser_application_mac.mm, which content doesn't have. What follows
// is as there: without it VoiceOver finds a window's three buttons and nothing else.

- (void)setForScreenReader:(BOOL)on {
  if (!on) {
    _forScreenReader.reset();
  } else if (!_forScreenReader) {
    _forScreenReader = content::BrowserAccessibilityState::GetInstance()
                           ->CreateScopedModeForProcess(
                               ui::kAXModeComplete | ui::AXMode::kFromPlatform |
                               ui::AXMode::kScreenReader);
  }
}

// Content has the app object watch whether VoiceOver runs, from the start and on every
// change, with its accessibility state as the context (BrowserAccessibilityStateImplMac).
- (void)observeValueForKeyPath:(NSString*)keyPath
                      ofObject:(id)object
                        change:(NSDictionary*)change
                       context:(void*)context {
  if ([keyPath isEqualToString:@"voiceOverEnabled"] &&
      context == content::BrowserAccessibilityState::GetInstance()) {
    if (NSNumber* on = base::apple::ObjCCast<NSNumber>(
            change[NSKeyValueChangeNewKey])) {
      _voiceOverOn = on.boolValue;
      [self setForScreenReader:_voiceOverOn];
    }
    return;
  }
  [super observeValueForKeyPath:keyPath
                       ofObject:object
                         change:change
                        context:context];
}

- (void)screenReaderAsksSettled {
  _screenReaderAsks = 0;
  [self setForScreenReader:YES];
}

// Another screen reader says it is there by setting this attribute, which Apple doesn't
// document. macOS sets it on and off again in passing too, so on waits for two seconds
// with no change. VoiceOver sets it as well, and is watched above instead.
- (void)accessibilitySetValue:(id)value forAttribute:(NSString*)attribute {
  if ([attribute isEqualToString:@"AXEnhancedUserInterface"] && !_voiceOverOn) {
    const BOOL on = [value boolValue];
    if (!on && _screenReaderAsks == 0) {
      [self setForScreenReader:NO];
    } else {
      _screenReaderAsks += on ? 1 : -1;
      [NSObject cancelPreviousPerformRequestsWithTarget:self
                                               selector:@selector
                                               (screenReaderAsksSettled)
                                                 object:nil];
      if (_screenReaderAsks > 0) {
        [self performSelector:@selector(screenReaderAsksSettled)
                   withObject:nil
                   afterDelay:2];
      }
    }
  }
  [super accessibilitySetValue:value forAttribute:attribute];
}

// Voice Control and other tools that aren't screen readers only read the app, and Apple's
// advice is to take the app's role being read as the ask.
- (NSAccessibilityRole)accessibilityRole {
  if (!_forScreenReader && !_forOtherTools) {
    _forOtherTools =
        content::BrowserAccessibilityState::GetInstance()
            ->CreateScopedModeForProcess(ui::kAXModeBasic |
                                         ui::AXMode::kFromPlatform);
  }
  return [super accessibilityRole];
}

@end

// Logout, restart and shutdown say so in the quit event's reason, which only this sees: by
// -terminate: AppKit has taken the event, and none is current. They wait, with the app
// running as ever, until Go refuses or the app ends.
@interface PBAppDelegate : NSObject <NSApplicationDelegate>
@end

@implementation PBAppDelegate

- (NSApplicationTerminateReply)applicationShouldTerminate:
    (NSApplication*)sender {
  if (!project_b::Engine::Get()) {
    return NSTerminateNow;
  }
  NSAppleEventDescriptor* event =
      [NSAppleEventManager sharedAppleEventManager].currentAppleEvent;
  if (![event attributeDescriptorForKeyword:kAEQuitReason]) {
    g_delegate_asked = true;
    // Another quit while one waits has nothing to add: the question is up.
    return g_system_quit == SystemQuit::kNone ? NSTerminateNow
                                              : NSTerminateCancel;
  }
  g_system_quit = SystemQuit::kWaits;
  // On a later turn, as Go may answer at once, and AppKit takes an answer only after this.
  content::GetUIThreadTaskRunner({})->PostTask(
      FROM_HERE, base::BindOnce([] {
        project_b::hooks::Args args;
        args.Int(1);
        project_b::hooks::Fire(PB_EVENT_QUIT_ASKED, args);
      }));
  return NSTerminateLater;
}

@end

// Every menu item Go made runs here: it tells Go which action was chosen.
@interface PBMenuTarget : NSObject
- (void)choose:(NSMenuItem*)item;
@end

@implementation PBMenuTarget

- (void)choose:(NSMenuItem*)item {
  project_b::hooks::Args args;
  args.Str(base::SysNSStringToUTF8(item.representedObject));
  project_b::hooks::Fire(PB_EVENT_MENU_CHOSEN, args);
}

@end

// Fills a menu's lists each time it opens, with their items as Go has them then. A list
// sits in the menu as a hidden placeholder naming it; its items follow it. A submenu that
// holds a list is filled when the menu holding it opens too, and shows disabled there
// while it has nothing in it.
@interface PBMenuLists : NSObject <NSMenuDelegate>
@end

// Watches the keys macOS App Shortcuts gives our menu items, and tells Go.
@interface PBKeyBindingsWatcher : NSObject
@end

namespace project_b {

void RefuseSystemQuit() {
  if (g_system_quit == SystemQuit::kWaits) {
    g_system_quit = SystemQuit::kNone;
    [NSApp replyToApplicationShouldTerminate:NO];
  }
}

namespace {

constexpr char kKeyEquivalents[] = "NSUserKeyEquivalents";

// The tags of a list's placeholder and of the items Go gave it.
constexpr NSInteger kListTag = 1;
constexpr NSInteger kListItemTag = 2;

PBMenuTarget* Target() {
  static PBMenuTarget* target = [[PBMenuTarget alloc] init];
  return target;
}

PBMenuLists* Lists() {
  static PBMenuLists* lists = [[PBMenuLists alloc] init];
  return lists;
}

int FlagsOf(int mods) {
  int flags = 0;
  if (mods & PB_MOD_CTRL) {
    flags |= ui::EF_CONTROL_DOWN;
  }
  if (mods & PB_MOD_ALT) {
    flags |= ui::EF_ALT_DOWN;
  }
  if (mods & PB_MOD_SHIFT) {
    flags |= ui::EF_SHIFT_DOWN;
  }
  if (mods & PB_MOD_CMD) {
    flags |= ui::EF_COMMAND_DOWN;
  }
  return flags;
}

NSMenu* BuildMenu(NSString* title, const base::ListValue& items);

NSMenuItem* BuildItem(const base::DictValue& item) {
  if (item.FindBool("separator").value_or(false)) {
    return [NSMenuItem separatorItem];
  }
  if (const std::string* list = item.FindString("list")) {
    NSMenuItem* placeholder = [[NSMenuItem alloc] initWithTitle:@""
                                                         action:nil
                                                  keyEquivalent:@""];
    placeholder.hidden = YES;
    placeholder.tag = kListTag;
    placeholder.representedObject = base::SysUTF8ToNSString(*list);
    return placeholder;
  }
  const std::string* title = item.FindString("title");
  NSString* ns_title = base::SysUTF8ToNSString(title ? *title : std::string());
  const base::ListValue* items = item.FindList("items");
  const std::string* role = item.FindString("role");
  // A submenu has items, or a role, for one the OS fills (Services).
  if (items || role) {
    NSMenuItem* parent = [[NSMenuItem alloc] initWithTitle:ns_title
                                                    action:nil
                                             keyEquivalent:@""];
    static const base::NoDestructor<base::ListValue> kNone;
    parent.submenu = BuildMenu(ns_title, items ? *items : *kNone);
    if (role && *role == "services") {
      NSApp.servicesMenu = parent.submenu;
    }
    return parent;
  }
  NSMenuItem* menu_item = [[NSMenuItem alloc] initWithTitle:ns_title
                                                     action:@selector(choose:)
                                              keyEquivalent:@""];
  menu_item.target = Target();
  const std::string* action = item.FindString("action");
  menu_item.representedObject =
      base::SysUTF8ToNSString(action ? *action : std::string());
  menu_item.enabled = item.FindBool("enabled").value_or(false);
  menu_item.state = item.FindBool("checked").value_or(false)
                        ? NSControlStateValueOn
                        : NSControlStateValueOff;
  if (const base::DictValue* key = item.FindDict("key")) {
    ui::Accelerator accelerator(
        static_cast<ui::KeyboardCode>(key->FindInt("code").value_or(0)),
        FlagsOf(key->FindInt("mods").value_or(0)));
    KeyEquivalentAndModifierMask* equivalent =
        ui::GetKeyEquivalentAndModifierMaskFromAccelerator(accelerator);
    menu_item.keyEquivalent = equivalent.keyEquivalent;
    menu_item.keyEquivalentModifierMask = equivalent.modifierMask;
  }
  return menu_item;
}

NSMenu* BuildMenu(NSString* title, const base::ListValue& items) {
  NSMenu* menu = [[NSMenu alloc] initWithTitle:title];
  // Go says which items are enabled; AppKit mustn't decide again.
  menu.autoenablesItems = NO;
  for (const base::Value& item : items) {
    if (item.is_dict()) {
      NSMenuItem* built = BuildItem(item.GetDict());
      if (built.tag == kListTag || built.submenu.delegate == Lists()) {
        menu.delegate = Lists();
      }
      [menu addItem:built];
    }
  }
  return menu;
}

// "@~n" is Cmd+Option+N: macOS writes the modifiers as @ Cmd, ~ Option, ^ Ctrl and
// $ Shift, then the key's character.
bool ParseKeyEquivalent(NSString* text, int* code, int* mods) {
  *mods = 0;
  NSUInteger i = 0;
  for (; i + 1 < text.length; i++) {
    switch ([text characterAtIndex:i]) {
      case '@':
        *mods |= PB_MOD_CMD;
        continue;
      case '~':
        *mods |= PB_MOD_ALT;
        continue;
      case '^':
        *mods |= PB_MOD_CTRL;
        continue;
      case '$':
        *mods |= PB_MOD_SHIFT;
        continue;
    }
    break;
  }
  if (i + 1 != text.length) {
    return false;
  }
  unichar c = [text characterAtIndex:i];
  if (c >= 'A' && c <= 'Z') {
    *mods |= PB_MOD_SHIFT;
  }
  *code = ui::KeyboardCodeFromCharCode(c);
  return *code != 0;
}

}  // namespace

void ReportModifiers(uint64_t flags) {
  int mods = 0;
  if (flags & NSEventModifierFlagControl) {
    mods |= PB_MOD_CTRL;
  }
  if (flags & NSEventModifierFlagOption) {
    mods |= PB_MOD_ALT;
  }
  if (flags & NSEventModifierFlagShift) {
    mods |= PB_MOD_SHIFT;
  }
  if (flags & NSEventModifierFlagCommand) {
    mods |= PB_MOD_CMD;
  }
  hooks::Args args;
  args.Int(mods);
  hooks::Fire(PB_EVENT_MODS_CHANGED, args);
}

namespace {

// Whether the app has launched, and the quit that waits for it.
bool g_launched = false;

base::OnceClosure& QuitAtLaunch() {
  static base::NoDestructor<base::OnceClosure> quit;
  return *quit;
}

}  // namespace

void InitMacApp() {
  CHECK_EQ(NSApp, nil);
  [PBApplication sharedApplication];
  // NSApp doesn't keep its delegate.
  static PBAppDelegate* delegate = [[PBAppDelegate alloc] init];
  NSApp.delegate = delegate;
  [NSNotificationCenter.defaultCenter
      addObserverForName:NSApplicationDidFinishLaunchingNotification
                  object:NSApp
                   queue:nil
              usingBlock:^(NSNotification*) {
                g_launched = true;
                if (QuitAtLaunch()) {
                  // The loop starts after this returns, and the quit runs in it.
                  content::GetUIThreadTaskRunner({})->PostTask(
                      FROM_HERE, std::move(QuitAtLaunch()));
                }
              }];
  [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
  // Go's menu has its own Full Screen item, so AppKit mustn't add another.
  [NSUserDefaults.standardUserDefaults
      registerDefaults:@{@"NSFullScreenMenuItemEverywhere" : @NO}];
}

void QuitOnceLaunched(base::OnceClosure quit) {
  if (g_launched) {
    // A logout goes on once the app has ended, and AppKit doesn't let its loop end while it
    // waits for the answer.
    if (g_system_quit == SystemQuit::kWaits) {
      g_system_quit = SystemQuit::kYes;
      [NSApp replyToApplicationShouldTerminate:YES];
    }
    std::move(quit).Run();
    return;
  }
  QuitAtLaunch() = std::move(quit);
  if (NSApp.modalWindow) {
    [NSApp stopModal];
    // Outside an event, a modal loop sees it was stopped only at its next one.
    [NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined
                                        location:NSZeroPoint
                                   modifierFlags:0
                                       timestamp:0
                                    windowNumber:0
                                         context:nil
                                         subtype:0
                                           data1:0
                                           data2:0]
             atStart:NO];
  }
}

void SetMainMenu(const std::string& json) {
  std::optional<base::Value> menu = base::JSONReader::Read(json, 0);
  if (!menu || !menu->is_list()) {
    LOG(WARNING) << "menu from Go isn't a list";
    return;
  }
  NSMenu* bar = [[NSMenu alloc] initWithTitle:@""];
  for (const base::Value& item : menu->GetList()) {
    if (!item.is_dict()) {
      continue;
    }
    NSMenuItem* top = BuildItem(item.GetDict());
    const std::string* role = item.GetDict().FindString("role");
    if (role && *role == "app") {
      // The app menu's title is the app's name, which AppKit fills in.
      top.submenu.title = @"";
    }
    if (role && *role == "window") {
      NSApp.windowsMenu = top.submenu;
    }
    [bar addItem:top];
  }
  NSApp.mainMenu = bar;
}

void RunAppCommand(int32_t command) {
  switch (command) {
    case PB_APP_ABOUT:
      [NSApp orderFrontStandardAboutPanel:nil];
      break;
    case PB_APP_HIDE:
      [NSApp hide:nil];
      break;
    case PB_APP_HIDE_OTHERS:
      [NSApp hideOtherApplications:nil];
      break;
    case PB_APP_SHOW_ALL:
      [NSApp unhideAllApplications:nil];
      break;
    case PB_APP_BRING_ALL_TO_FRONT:
      [NSApp arrangeInFront:nil];
      break;
  }
}

void ReportOSKeyBindings() {
  // All Applications first, then ours over them, as macOS applies them.
  NSMutableDictionary* all = [NSMutableDictionary dictionary];
  NSDictionary* global = [NSUserDefaults.standardUserDefaults
      persistentDomainForName:NSGlobalDomain][@(kKeyEquivalents)];
  NSDictionary* ours =
      [NSUserDefaults.standardUserDefaults dictionaryForKey:@(kKeyEquivalents)];
  for (NSDictionary* d in @[ global ?: @{}, ours ?: @{} ]) {
    [all addEntriesFromDictionary:d];
  }
  base::DictValue out;
  for (NSString* title in all) {
    id value = all[title];
    int code = 0;
    int mods = 0;
    if (![value isKindOfClass:[NSString class]] ||
        !ParseKeyEquivalent(value, &code, &mods)) {
      continue;
    }
    out.Set(base::SysNSStringToUTF8(title),
            base::DictValue().Set("code", code).Set("mods", mods));
  }
  hooks::Args args;
  args.Str(base::WriteJson(out).value_or("{}"));
  hooks::Fire(PB_EVENT_OS_BINDINGS, args);
}

void WatchOSKeyBindings() {
  static PBKeyBindingsWatcher* watcher = [[PBKeyBindingsWatcher alloc] init];
  [NSUserDefaults.standardUserDefaults addObserver:watcher
                                        forKeyPath:@(kKeyEquivalents)
                                           options:0
                                           context:nullptr];
  ReportOSKeyBindings();
}

}  // namespace project_b

@implementation PBMenuLists

- (void)menuNeedsUpdate:(NSMenu*)menu {
  for (NSMenuItem* item in [menu.itemArray copy]) {
    if (item.tag == project_b::kListItemTag) {
      [menu removeItem:item];
    }
  }
  for (NSMenuItem* placeholder in [menu.itemArray copy]) {
    if (placeholder.tag != project_b::kListTag) {
      continue;
    }
    project_b::hooks::Args args;
    args.Str(base::SysNSStringToUTF8(placeholder.representedObject));
    PBValue result;
    if (!project_b::hooks::Ask(PB_EVENT_MENU_LIST, args, &result)) {
      continue;
    }
    std::optional<base::Value> items =
        base::JSONReader::Read(project_b::hooks::TakeString(result), 0);
    if (!items || !items->is_list()) {
      continue;
    }
    NSInteger at = [menu indexOfItem:placeholder] + 1;
    for (const base::Value& item : items->GetList()) {
      if (!item.is_dict()) {
        continue;
      }
      NSMenuItem* built = project_b::BuildItem(item.GetDict());
      built.tag = project_b::kListItemTag;
      [menu insertItem:built atIndex:at++];
    }
  }
  for (NSMenuItem* item in menu.itemArray) {
    if (item.submenu.delegate != self) {
      continue;
    }
    [self menuNeedsUpdate:item.submenu];
    item.enabled = [item.submenu.itemArray
                       indexOfObjectPassingTest:^BOOL(NSMenuItem* shown, NSUInteger,
                                                      BOOL*) {
                         return !shown.hidden;
                       }] != NSNotFound;
  }
}

@end

@implementation PBKeyBindingsWatcher

// Another process (System Settings) changed them; KVO tells us on our main thread.
- (void)observeValueForKeyPath:(NSString*)keyPath
                      ofObject:(id)object
                        change:(NSDictionary*)change
                       context:(void*)context {
  project_b::ReportOSKeyBindings();
}

@end
