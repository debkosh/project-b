#include "project_b/engine/browser/browser_main_parts.h"

#include "base/android/path_utils.h"
#include "base/check.h"
#include "base/files/file_path.h"
#include "base/files/file_util.h"
#include "base/functional/bind.h"
#include "base/functional/callback_helpers.h"
#include "content/public/browser/network_service_instance.h"
#include "services/cert_verifier/public/mojom/cert_verifier_service_factory.mojom.h"
#include "project_b/engine/browser/browser_context.h"
#include "project_b/engine/browser/child_processes.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/go.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/hooks_gen.h"
#include "project_b/engine/browser/shell_page.h"
#include "project_b/engine/browser/timeline.h"
#include "project_b/engine/browser/window.h"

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

// Android owns the message loop and the window, so the window can't come first here as it does on
// the Mac. Java asks for StartApp once content says it's ready.
int BrowserMainParts::PreMainMessageLoopRun() {
  timeline::Mark("content.ready");
  // Certificates are checked against Chromium's own root store, as Chrome on Android does
  // (system_network_context_manager.cc) and as the desktop does always, not by Android's
  // verifier. Android's, on a chain it can't trust, a wrong clock's included, fetches up to
  // 5 issuers over plain http, and on a network that drops port 80 the page waits until
  // it times out instead of showing why it failed (docs/fragility.md). Before the first
  // network context, so every one starts with it.
  content::GetCertVerifierServiceFactory()->SetUseChromeRootStore(true, base::DoNothing());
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
      base::BindRepeating(
          [](content::BrowserContext* context, const base::FilePath& dir) {
            return context;
          },
          browser_context_.get()),
      base::DoNothing());
  // Go claimed the profile before content started (BrowserActivity, GoCore.init).
  Go().start(Engine::Calls(), blocked_hosts.c_str(), skip_welcome);
  child_processes_ = std::make_unique<ChildProcesses>();
}

void BrowserMainParts::WillRunMainMessageLoop(
    std::unique_ptr<base::RunLoop>& run_loop) {}

void BrowserMainParts::PostMainMessageLoopRun() {}

}  // namespace project_b
