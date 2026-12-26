// The desktop's startup, the Mac's and Linux's; Android's is android/browser_main_parts_android.cc.

#include "project_b/engine/browser/browser_main_parts.h"

#include "build/build_config.h"
#include "base/check.h"
#include "base/command_line.h"
#include "base/files/file_path.h"
#include "base/files/file_util.h"
#include "base/functional/bind.h"
#include "base/location.h"
#include "base/no_destructor.h"
#include "base/run_loop.h"
#include "content/public/browser/browser_task_traits.h"
#include "content/public/browser/browser_thread.h"
#include "content/public/browser/web_contents.h"
#include "content/public/common/result_codes.h"
#include "project_b/engine/browser/browser_context.h"
#include "project_b/engine/browser/child_processes.h"
#include "project_b/engine/browser/devtools.h"
#include "project_b/engine/browser/devtools_window.h"
#include "project_b/engine/browser/driver.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/tab_sleep.h"
#include "project_b/engine/browser/go.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/hooks_gen.h"
#include "project_b/engine/browser/page_tab.h"
#include "project_b/engine/browser/shell_page.h"
#include "project_b/engine/browser/timeline.h"
#include "project_b/engine/browser/window.h"
#include "project_b/engine/common/extensions_on.h"

#if BUILDFLAG(PB_EXTENSIONS)
#include "project_b/engine/extensions/browser/extensions.h"
#endif

#if BUILDFLAG(IS_MAC)
#include "project_b/engine/browser/mac_app.h"
#endif
#if BUILDFLAG(IS_LINUX)
#include "device/bluetooth/bluetooth_adapter_factory.h"
#include "device/bluetooth/dbus/dbus_bluez_manager_wrapper_linux.h"
#include "ui/aura/screen_ozone.h"
#endif

namespace project_b {

namespace {

base::FilePath& Profile() {
  static base::NoDestructor<base::FilePath> profile;
  return *profile;
}

base::FilePath& Copy() {
  static base::NoDestructor<base::FilePath> copy;
  return *copy;
}

}  // namespace

base::FilePath ProfileDir() {
  return Profile();
}

base::FilePath CopyDir() {
  return Copy();
}

void SetCopyDir(const base::FilePath& dir) {
  Copy() = dir;
}

base::FilePath ChromiumDataDir() {
  return ProfileDir().Append("chromium");
}

BrowserMainParts::BrowserMainParts() = default;
BrowserMainParts::~BrowserMainParts() = default;

int BrowserMainParts::PostCreateThreads() {
  performance_manager_ = StartPerformanceManager();
  return content::RESULT_CODE_NORMAL_EXIT;
}

int BrowserMainParts::PreMainMessageLoopRun() {
  const base::CommandLine* command_line =
      base::CommandLine::ForCurrentProcess();
  timeline::Mark("content.ready");

#if BUILDFLAG(IS_MAC)
  screen_ = std::make_unique<display::ScopedNativeScreen>();
#else
  // The displays, as Ozone reports them, once content has started Ozone.
  screen_ = std::make_unique<aura::ScreenOzone>();
#endif
  // Our pages' context comes first, and only it can load them. The profile's comes when
  // Go opens the profile: at once, or once the picker has chosen it.
  pages_context_ = std::make_unique<BrowserContext>();
  RegisterShellWebUI(pages_context_.get());

  // Quitting ends the run loop on a later task, so whatever asked for it returns first.
  engine_ = std::make_unique<Engine>(
      pages_context_.get(),
      base::BindRepeating(&BrowserMainParts::OpenProfile, base::Unretained(this)),
      base::BindRepeating(
          [](base::RepeatingClosure* quit) {
#if BUILDFLAG(IS_MAC)
            content::GetUIThreadTaskRunner({})->PostTask(
                FROM_HERE, base::BindOnce(&QuitOnceLaunched, *quit));
#else
            content::GetUIThreadTaskRunner({})->PostTask(FROM_HERE, *quit);
#endif
          },
          &quit_));

  Go().start(Engine::Calls(),
             command_line->GetSwitchValueASCII("block").c_str(),
             command_line->HasSwitch("skip-welcome"));
#if BUILDFLAG(IS_MAC)
  WatchOSKeyBindings();
#endif
  child_processes_ = std::make_unique<ChildProcesses>();
  StartRemoteDebugging();

  if (command_line->HasSwitch("pb-driver")) {
    StartDriver(command_line->GetSwitchValuePath("pb-driver"));
  }
  return 0;
}

content::BrowserContext* BrowserMainParts::OpenProfile(
    const base::FilePath& dir) {
  Profile() = dir;
  CHECK(base::CreateDirectory(ChromiumDataDir()));
  browser_context_ = std::make_unique<BrowserContext>(ChromiumDataDir());
#if BUILDFLAG(PB_EXTENSIONS)
  // The extension runtime comes up with the profile and loads what is installed, so Go
  // finds it ready when the profile's managers start.
  if (ExtensionsOn()) {
    extensions_ = std::make_unique<Extensions>(browser_context_.get());
  }
#endif
  return browser_context_.get();
}

void BrowserMainParts::WillRunMainMessageLoop(
    std::unique_ptr<base::RunLoop>& run_loop) {
  quit_ = run_loop->QuitClosure();
}

void BrowserMainParts::PostMainMessageLoopRun() {
  StopRemoteDebugging();
#if BUILDFLAG(IS_MAC)
  CloseDevToolsWindows();
#endif
  child_processes_.reset();
  Go().stop();
  engine_.reset();
#if BUILDFLAG(PB_EXTENSIONS)
  extensions_.reset();
#endif
  browser_context_.reset();
  pages_context_.reset();
  performance_manager_.reset();
  screen_.reset();
}

#if BUILDFLAG(IS_LINUX)
void BrowserMainParts::PostCreateMainMessageLoop() {
  bluez::DBusBluezManagerWrapperLinux::Initialize();
}

void BrowserMainParts::PostDestroyThreads() {
  device::BluetoothAdapterFactory::Shutdown();
  bluez::DBusBluezManagerWrapperLinux::Shutdown();
}
#endif

}  // namespace project_b
