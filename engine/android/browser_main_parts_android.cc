#include "project_b/engine/browser/browser_main_parts.h"

#include "base/android/path_utils.h"
#include "base/check.h"
#include "base/files/file_path.h"
#include "base/files/file_util.h"
#include "base/functional/bind.h"
#include "base/functional/callback_helpers.h"
#include "content/public/common/result_codes.h"
#include "net/android/network_change_notifier_factory_android.h"
#include "net/base/network_change_notifier.h"
#include "project_b/engine/browser/browser_context.h"
#include "project_b/engine/browser/child_processes.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/go.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/hooks_gen.h"
#include "project_b/engine/browser/shell_page.h"
#include "project_b/engine/browser/timeline.h"
#include "project_b/engine/browser/window.h"
#include "project_b/engine/buildflags/buildflags.h"
#include "project_b/engine/common/extensions_on.h"

#if BUILDFLAG(PB_EXTENSIONS)
#include "project_b/engine/extensions/browser/extensions.h"
#endif

namespace project_b {

namespace {
BrowserMainParts* g_parts = nullptr;
}  // namespace

base::FilePath ProfileDir() {
  base::FilePath data;
  CHECK(base::android::GetDataDirectory(&data));
  return data.Append("profile");
}

base::FilePath ChromiumDataDir() {
  return ProfileDir().Append("chromium");
}

// Android has one profile, and the copy keeps its files there.
base::FilePath CopyDir() {
  return ProfileDir();
}

BrowserMainParts::BrowserMainParts() {
  g_parts = this;
}

BrowserMainParts::~BrowserMainParts() = default;

// static
BrowserMainParts* BrowserMainParts::Get() {
  return g_parts;
}

// Content makes its network notifier right after this. On Android it can only make the one that
// hears Android's networks if the embedder names it, as Chrome does; with none named it makes
// one that says no connection for good, and every page's navigator.onLine is false
// (docs/fragility.md, "Every page on a phone heard it was offline").
int BrowserMainParts::PreEarlyInitialization() {
  net::NetworkChangeNotifier::SetFactory(
      new net::NetworkChangeNotifierFactoryAndroid());
  return content::RESULT_CODE_NORMAL_EXIT;
}

// Android owns the message loop and the window, so the window can't come first here as it does on
// the Mac. Java asks for StartApp once content says it's ready.
int BrowserMainParts::PreMainMessageLoopRun() {
  timeline::Mark("content.ready");
  CHECK(base::CreateDirectory(ChromiumDataDir()));
  browser_context_ = std::make_unique<BrowserContext>(ChromiumDataDir());
  RegisterShellWebUI(browser_context_.get());
  return 0;
}

void BrowserMainParts::StartApp(const std::string& blocked_hosts,
                                bool skip_welcome) {
  // Android ends the app with the activity, which Engine::Quit finishes.
  // One context, for our pages and the tabs alike, made with content: opening the profile
  // finds it there.
  engine_ = std::make_unique<Engine>(
      browser_context_.get(),
      base::BindRepeating(&BrowserMainParts::OpenProfile, base::Unretained(this)),
      base::DoNothing());
  // Go claimed the profile before content started (BrowserActivity, GoCore.init).
  Go().start(Engine::Calls(), blocked_hosts.c_str(), skip_welcome);
  child_processes_ = std::make_unique<ChildProcesses>();
}

content::BrowserContext* BrowserMainParts::OpenProfile(
    const base::FilePath& dir) {
#if BUILDFLAG(PB_EXTENSIONS)
  // As on the desktop: ready when the profile's managers start in Go.
  if (ExtensionsOn()) {
    extensions_ = std::make_unique<Extensions>(browser_context_.get());
  }
#endif
  return browser_context_.get();
}

void BrowserMainParts::WillRunMainMessageLoop(
    std::unique_ptr<base::RunLoop>& run_loop) {}

void BrowserMainParts::PostMainMessageLoopRun() {}

}  // namespace project_b
