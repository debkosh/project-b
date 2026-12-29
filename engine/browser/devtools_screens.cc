#include "project_b/engine/browser/devtools_screens.h"

#include <memory>
#include <string_view>
#include <utility>

#include "base/containers/span.h"
#include "base/functional/bind.h"
#include "base/memory/ref_counted_memory.h"
#include "base/memory/weak_ptr.h"
#include "base/no_destructor.h"
#include "base/strings/strcat.h"
#include "base/strings/string_number_conversions.h"
#include "base/strings/string_util.h"
#include "base/strings/utf_string_conversions.h"
#include "base/values.h"
#include "content/public/browser/browser_task_traits.h"
#include "content/public/browser/browser_thread.h"
#include "content/public/browser/devtools_agent_host.h"
#include "content/public/browser/devtools_agent_host_client.h"
#include "content/public/browser/devtools_frontend_host.h"
#include "content/public/browser/navigation_controller.h"
#include "content/public/browser/navigation_handle.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/url_data_source.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_delegate.h"
#include "content/public/browser/web_contents_observer.h"
#include "content/public/browser/web_contents_user_data.h"
#include "content/public/common/url_constants.h"
#include "ipc/constants.mojom.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/page_tab.h"
#include "services/network/public/mojom/content_security_policy.mojom.h"
#include "url/gurl.h"

namespace project_b {

namespace {

// The packed screens. Go loads Chrome's address for them (core/cmd/lib, PageURL).
constexpr char kHost[] = "devtools";
constexpr char kColoursHost[] = "theme";
constexpr std::string_view kBundled = "/bundled/";
// Chrome's (chrome/browser/devtools/devtools_ui_bindings.cc): a longer message goes in parts.
constexpr size_t kMaxChunk = IPC::mojom::kChannelMaximumMessageSize / 4;

bool IsScreens(const GURL& url) {
  return url.SchemeIs(content::kChromeDevToolsScheme) && url.host() == kHost;
}

// Serves the packed screens, from the app's own resources and nowhere else. It is in our
// pages' context alone, so a tab has nothing at devtools://.
class ScreensDataSource : public content::URLDataSource {
 public:
  std::string GetSource() override { return kHost; }

  void StartDataRequest(const GURL& url,
                        const content::WebContents::Getter& wc_getter,
                        GotDataCallback callback) override {
    std::string_view path = url.path();
    std::move(callback).Run(
        path.starts_with(kBundled)
            ? content::DevToolsFrontendHost::GetFrontendResourceBytes(
                  path.substr(kBundled.size()))
            : nullptr);
  }

  std::string GetMimeType(const GURL& url) override {
    const std::string name = url.ExtractFileName();
    static constexpr std::pair<std::string_view, const char*> kTypes[] = {
        {".js", "text/javascript"},   {".css", "text/css"},
        {".svg", "image/svg+xml"},    {".png", "image/png"},
        {".avif", "image/avif"},      {".json", "application/json"},
        {".wasm", "application/wasm"}};
    for (const auto& [ending, type] : kTypes) {
      if (base::EndsWith(name, ending)) {
        return type;
      }
    }
    return "text/html";
  }

  // As Chrome's for the same screens, without its server for older ones.
  std::string GetContentSecurityPolicy(
      network::mojom::CSPDirectiveName directive) override {
    switch (directive) {
      case network::mojom::CSPDirectiveName::ObjectSrc:
        return "object-src 'none';";
      case network::mojom::CSPDirectiveName::ScriptSrc:
        return "script-src 'self';";
      default:
        return std::string();
    }
  }

  bool ShouldDenyXFrameOptions() override { return false; }
  bool ShouldServeMimeTypeAsContentTypeHeader() override { return true; }
  bool ShouldServiceRequest(const GURL& url,
                            content::BrowserContext* browser_context,
                            int render_process_id) override {
    return IsScreens(url);
  }
};

// The colours of the browser's own theme, which the screens ask for before they draw light or
// dark: without an answer they stay light. Chrome's source sends a whole palette
// (chrome/browser/ui/webui/theme_source.cc). Ours names Chrome's plain one, which they carry.
class ColoursDataSource : public content::URLDataSource {
 public:
  std::string GetSource() override { return kColoursHost; }
  void StartDataRequest(const GURL& url,
                        const content::WebContents::Getter& wc_getter,
                        GotDataCallback callback) override {
    std::move(callback).Run(base::MakeRefCounted<base::RefCountedString>(
        std::string("html{--user-color-source:baseline-default}")));
  }
  std::string GetMimeType(const GURL& url) override { return "text/css"; }
  bool ShouldServeMimeTypeAsContentTypeHeader() override { return true; }
  bool ShouldServiceRequest(const GURL& url,
                            content::BrowserContext* browser_context,
                            int render_process_id) override {
    return url.SchemeIs(content::kChromeDevToolsScheme) &&
           url.host() == kColoursHost;
  }
};

// What the person set in the screens, for every tab of them until the app quits.
base::DictValue& Preferences() {
  static base::NoDestructor<base::DictValue> preferences;
  return *preferences;
}

// One tab's screens, and what goes between them and the tab they are for. It lives as long as
// their page's contents. The messages are content_shell's
// (content/shell/browser/shell_devtools_bindings.cc).
class DevToolsScreens : public content::WebContentsObserver,
                        public content::WebContentsUserData<DevToolsScreens>,
                        public content::DevToolsAgentHostClient {
 public:
  DevToolsScreens(const DevToolsScreens&) = delete;
  DevToolsScreens& operator=(const DevToolsScreens&) = delete;
  ~DevToolsScreens() override = default;

  void Detach() {
    if (agent_host_) {
      agent_host_->DetachClient(this);
      agent_host_ = nullptr;
    }
  }

 private:
  friend content::WebContentsUserData<DevToolsScreens>;

  DevToolsScreens(content::WebContents* screens, content::WebContents* inspected)
      : content::WebContentsObserver(screens),
        content::WebContentsUserData<DevToolsScreens>(*screens),
        inspected_(inspected->GetWeakPtr()) {}

  void Attach() {
    Detach();
    if (content::WebContents* page = inspected_.get()) {
      agent_host_ = content::DevToolsAgentHost::GetOrCreateForTab(page);
      agent_host_->AttachClient(this);
    }
  }

  // Runs DevToolsAPI's method in the screens, while their page is there: detaching sends them a
  // last message, which comes once a closing tab's frame has let go of its connection, and would
  // open a second. Chrome's drops it so too (devtools_ui_bindings.cc).
  void Call(const char* method, base::ListValue args) {
    content::RenderFrameHost* frame = web_contents()->GetPrimaryMainFrame();
    if (!frame->IsRenderFrameLive()) {
      return;
    }
    frame->AllowInjectingJavaScript();
    frame->ExecuteJavaScriptMethod(u"DevToolsAPI", base::ASCIIToUTF16(method),
                                   std::move(args), base::NullCallback());
  }

  // Every message has a number, and a caller waiting on one gets its answer by it.
  void Answer(int id, base::DictValue answer) {
    Call("embedderMessageAck",
         base::ListValue().Append(id).Append(std::move(answer)));
  }

  void OnMessage(base::DictValue message) {
    const std::string* method = message.FindString("method");
    if (!method) {
      return;
    }
    base::ListValue none;
    base::ListValue* found = message.FindList("params");
    base::ListValue& params = found ? *found : none;
    const std::string* text =
        params.empty() ? nullptr : params[0].GetIfString();
    base::DictValue answer;

    if (*method == "dispatchProtocolMessage") {
      if (agent_host_ && text) {
        agent_host_->DispatchProtocolMessage(this, base::as_byte_span(*text));
      }
      return;
    }
    if (*method == "loadCompleted") {
      // Their right-click menus are their own to draw.
      Call("setUseSoftMenu", base::ListValue().Append(true));
    } else if (*method == "getPreferences") {
      answer = Preferences().Clone();
    } else if (*method == "setPreference") {
      if (text && params.size() == 2 && params[1].is_string()) {
        Preferences().Set(*text, params[1].Clone());
      }
    } else if (*method == "removePreference") {
      if (text) {
        Preferences().Remove(*text);
      }
    } else if (*method == "clearPreferences") {
      Preferences().clear();
    } else if (*method == "requestFileSystems") {
      Call("fileSystemsLoaded", base::ListValue().Append(base::ListValue()));
    } else if (*method == "save") {
      // Saving to a file isn't built, and they wait to hear.
      if (text) {
        Call("canceledSaveURL", base::ListValue().Append(*text));
      }
    } else if (*method == "loadNetworkResource") {
      // They ask the tab's page first, which can; this is their other way.
      answer.Set("statusCode", 404);
    } else if (*method == "reattach") {
      Attach();
    } else if (*method == "bringToFront") {
      AskGo(&content::WebContentsDelegate::ActivateContents);
    } else if (*method == "closeWindow") {
      AskGo(&content::WebContentsDelegate::CloseContents);
    } else if (*method == "openInNewTab") {
      if (text) {
        OpenTab(GURL(*text));
      }
    }
    // Any other asks for what isn't built, or counts what was used: an empty answer.
    Answer(message.FindInt("id").value_or(0), std::move(answer));
  }

  // Asks Go to show or close the screens' tab, as a page's own asks reach it, on a later task,
  // as this is inside a message of theirs.
  void AskGo(void (content::WebContentsDelegate::*ask)(content::WebContents*)) {
    content::GetUIThreadTaskRunner({})->PostTask(
        FROM_HERE,
        base::BindOnce(
            [](base::WeakPtr<content::WebContents> screens,
               void (content::WebContentsDelegate::*ask)(content::WebContents*)) {
              if (screens && screens->GetDelegate()) {
                (screens->GetDelegate()->*ask)(screens.get());
              }
            },
            web_contents()->GetWeakPtr(), ask));
  }

  // A link in the screens opens as a tab, in the workspace of the tab they are for.
  void OpenTab(const GURL& url) {
    content::WebContents* page = inspected_.get();
    PageTab* opener = page ? Engine::Get()->tab(hooks::TabOf(page)) : nullptr;
    if (!opener || !url.SchemeIsHTTPOrHTTPS()) {
      return;
    }
    PageTab* tab = Engine::Get()->CreateTab(opener->workspace());
    Engine::TabOpened(opener->id(), tab->id(), url, /*foreground=*/true,
                      /*new_window=*/false, /*tapped=*/true);
    tab->contents()->GetController().LoadURLWithParams(
        content::NavigationController::LoadURLParams(url));
  }

  // content::WebContentsObserver, of the screens. Only the packed ones get the bridge.
  void ReadyToCommitNavigation(content::NavigationHandle* handle) override {
    if (!handle->IsInPrimaryMainFrame() || handle->IsSameDocument()) {
      return;
    }
    Detach();
    frontend_host_.reset();
    if (IsScreens(handle->GetURL())) {
      frontend_host_ = content::DevToolsFrontendHost::Create(
          handle->GetRenderFrameHost(),
          base::BindRepeating(&DevToolsScreens::OnMessage,
                              base::Unretained(this)));
    }
  }
  void PrimaryMainDocumentElementAvailable() override {
    if (frontend_host_) {
      Attach();
    }
  }

  // Before the page goes: as a client leaves, content asks what each page is (IsDevTools).
  void WebContentsDestroyed() override {
    Detach();
    frontend_host_.reset();
  }

  // content::DevToolsAgentHostClient:
  void DispatchProtocolMessage(content::DevToolsAgentHost* agent_host,
                               base::span<const uint8_t> message) override {
    const std::string_view text = base::as_string_view(message);
    if (text.size() < kMaxChunk) {
      Call("dispatchMessage", base::ListValue().Append(text));
      return;
    }
    for (size_t at = 0; at < text.size(); at += kMaxChunk) {
      Call("dispatchMessageChunk",
           base::ListValue()
               .Append(text.substr(at, kMaxChunk))
               .Append(base::NumberToString(at ? 0 : text.size())));
    }
  }
  // The tab they are for has gone, and Go closes theirs.
  void AgentHostClosed(content::DevToolsAgentHost* agent_host) override {
    agent_host_ = nullptr;
  }

  const base::WeakPtr<content::WebContents> inspected_;
  std::unique_ptr<content::DevToolsFrontendHost> frontend_host_;
  scoped_refptr<content::DevToolsAgentHost> agent_host_;

  WEB_CONTENTS_USER_DATA_KEY_DECL();
};

WEB_CONTENTS_USER_DATA_KEY_IMPL(DevToolsScreens);

}  // namespace

void MakeDevTools(PageTab* tools, PageTab* inspected) {
  content::BrowserContext* context = Engine::Get()->pages_context();
  content::URLDataSource::Add(context, std::make_unique<ScreensDataSource>());
  content::URLDataSource::Add(context, std::make_unique<ColoursDataSource>());
  DevToolsScreens::CreateForWebContents(tools->contents(), inspected->contents());
}

bool IsDevTools(content::WebContents* contents) {
  return contents && DevToolsScreens::FromWebContents(contents);
}

void DetachDevTools() {
  for (const auto& [id, tab] : Engine::Get()->tabs()) {
    if (auto* screens = DevToolsScreens::FromWebContents(tab->contents())) {
      screens->Detach();
    }
  }
}

}  // namespace project_b
