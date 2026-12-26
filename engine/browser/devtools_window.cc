#include "project_b/engine/browser/devtools_window.h"

#include <map>
#include <optional>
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
#include "components/input/native_web_keyboard_event.h"
#include "content/public/browser/browser_task_traits.h"
#include "content/public/browser/browser_thread.h"
#include "content/public/browser/devtools_agent_host.h"
#include "content/public/browser/devtools_agent_host_client.h"
#include "content/public/browser/devtools_frontend_host.h"
#include "content/public/browser/navigation_controller.h"
#include "content/public/browser/navigation_handle.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/render_widget_host_view.h"
#include "content/public/browser/url_data_source.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_delegate.h"
#include "content/public/browser/web_contents_observer.h"
#include "content/public/common/url_constants.h"
#include "ipc/constants.mojom.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/page_tab.h"
#include "project_b/engine/browser/window.h"
#include "services/network/public/mojom/content_security_policy.mojom.h"
#include "third_party/blink/public/common/input/web_input_event.h"
#include "ui/events/keycodes/keyboard_codes.h"
#include "url/gurl.h"

namespace project_b {

namespace {

// Chrome's address for the packed screens. No can_dock: they are in a window of their own.
// targetType=tab: they talk to the tab, and so stay with it from page to page.
constexpr char kHost[] = "devtools";
constexpr char kColoursHost[] = "theme";
constexpr std::string_view kBundled = "/bundled/";
constexpr char kScreens[] =
    "devtools://devtools/bundled/devtools_app.html?targetType=tab";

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

// What the person set in the screens, for every window until the app quits.
base::DictValue& Preferences() {
  static base::NoDestructor<base::DictValue> preferences;
  return *preferences;
}

// One window: the screens, and what goes between them and the tab. The messages are
// content_shell's (content/shell/browser/shell_devtools_bindings.cc).
class DevToolsWindow : public content::WebContentsDelegate,
                       public content::WebContentsObserver,
                       public content::DevToolsAgentHostClient {
 public:
  explicit DevToolsWindow(content::WebContents* inspected)
      : inspected_(this, inspected) {
    content::BrowserContext* context = Engine::Get()->pages_context();
    content::URLDataSource::Add(context, std::make_unique<ScreensDataSource>());
    content::URLDataSource::Add(context, std::make_unique<ColoursDataSource>());
    screens_ = content::WebContents::Create(
        content::WebContents::CreateParams(context));
    screens_->SetDelegate(this);
    Observe(screens_.get());
    frame_ = DevToolsFrame::Create(
        screens_.get(),
        base::BindOnce(&DevToolsWindow::Close, base::Unretained(this)));
    ShowTitle();
    screens_->GetController().LoadURLWithParams(
        content::NavigationController::LoadURLParams(GURL(kScreens)));
    BringToFront();
  }
  DevToolsWindow(const DevToolsWindow&) = delete;
  DevToolsWindow& operator=(const DevToolsWindow&) = delete;

  ~DevToolsWindow() override {
    Detach();
    Observe(nullptr);
    frontend_host_.reset();
    screens_->SetDelegate(nullptr);
    frame_.reset();
  }

  content::WebContents* screens() const { return screens_.get(); }
  void SetTheme(int theme) { frame_->SetTheme(theme); }

  void BringToFront() {
    frame_->BringToFront();
    screens_->Focus();
  }

 private:
  // The tab's page: the window is titled after it, and goes with it.
  class Inspected : public content::WebContentsObserver {
   public:
    Inspected(DevToolsWindow* window, content::WebContents* contents)
        : content::WebContentsObserver(contents), window_(window) {}

   private:
    void TitleWasSet(content::NavigationEntry* entry) override {
      window_->ShowTitle();
    }
    void DidFinishNavigation(content::NavigationHandle* handle) override {
      window_->ShowTitle();
    }
    void WebContentsDestroyed() override { window_->Close(); }

    const raw_ptr<DevToolsWindow> window_;
  };

  void ShowTitle() {
    if (content::WebContents* page = inspected_.web_contents()) {
      frame_->SetTitle(base::StrCat({u"Developer Tools: ", page->GetTitle()}));
    }
  }

  // It may be asked from inside an event of its own or the tab's, so it goes on a later task.
  void Close();

  void Detach() {
    if (agent_host_) {
      agent_host_->DetachClient(this);
      agent_host_ = nullptr;
    }
  }

  void Attach() {
    Detach();
    if (content::WebContents* page = inspected_.web_contents()) {
      agent_host_ = content::DevToolsAgentHost::GetOrCreateForTab(page);
      agent_host_->AttachClient(this);
    }
  }

  // Runs DevToolsAPI's method in the screens.
  void Call(const char* method, base::ListValue args) {
    content::RenderFrameHost* frame = screens_->GetPrimaryMainFrame();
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
      BringToFront();
    } else if (*method == "closeWindow") {
      Close();
    } else if (*method == "openInNewTab") {
      if (text) {
        OpenTab(GURL(*text));
      }
    }
    // Any other asks for what isn't built, or counts what was used: an empty answer.
    Answer(message.FindInt("id").value_or(0), std::move(answer));
  }

  // A link in the screens opens as a tab, in the workspace of the tab they are for.
  void OpenTab(const GURL& url) {
    content::WebContents* page = inspected_.web_contents();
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
          base::BindRepeating(&DevToolsWindow::OnMessage,
                              base::Unretained(this)));
    }
  }
  void PrimaryMainDocumentElementAvailable() override {
    if (frontend_host_) {
      Attach();
    }
  }

  // content::WebContentsDelegate. Go hears no key first here; one the screens don't use goes
  // to the menu bar, but for the one that closes a window, which means this one.
  bool HandleKeyboardEvent(content::WebContents* source,
                           const input::NativeWebKeyboardEvent& event) override {
    const int held =
        event.GetModifiers() & blink::WebInputEvent::kKeyModifiers;
    if (event.GetType() == blink::WebInputEvent::Type::kRawKeyDown &&
        event.windows_key_code == ui::VKEY_W &&
        held == blink::WebInputEvent::kMetaKey) {
      Close();
      return true;
    }
    return Window::HandleUnhandledKey(event);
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
  void AgentHostClosed(content::DevToolsAgentHost* agent_host) override {
    agent_host_ = nullptr;
    Close();
  }

  Inspected inspected_;
  std::unique_ptr<content::WebContents> screens_;
  std::unique_ptr<DevToolsFrame> frame_;
  std::unique_ptr<content::DevToolsFrontendHost> frontend_host_;
  scoped_refptr<content::DevToolsAgentHost> agent_host_;
  base::WeakPtrFactory<DevToolsWindow> weak_factory_{this};
};

// The open windows, by the tab's page. A page that has gone is a key until its window has.
using Windows =
    std::map<const content::WebContents*, std::unique_ptr<DevToolsWindow>>;
Windows& All() {
  static base::NoDestructor<Windows> windows;
  return *windows;
}

void DevToolsWindow::Close() {
  content::GetUIThreadTaskRunner({})->PostTask(
      FROM_HERE, base::BindOnce(
                     [](base::WeakPtr<DevToolsWindow> self) {
                       for (auto it = All().begin(); self && it != All().end(); ++it) {
                         if (it->second.get() == self.get()) {
                           // Out of the list first, as in CloseDevToolsWindows.
                           auto closing = All().extract(it);
                           return;
                         }
                       }
                     },
                     weak_factory_.GetWeakPtr()));
}

}  // namespace

void OpenDevToolsWindow(content::WebContents* inspected) {
  auto it = All().find(inspected);
  if (it != All().end()) {
    it->second->BringToFront();
    return;
  }
  All().emplace(inspected, std::make_unique<DevToolsWindow>(inspected));
}

void CloseDevToolsWindows() {
  // As one lets go of its tab, content asks what each page is (IsDevToolsWindow), so the list
  // is emptied before any of them goes: read while it was emptied, it crashed the app.
  Windows closing;
  closing.swap(All());
}

void SetDevToolsTheme(int theme) {
  for (const auto& [page, window] : All()) {
    window->SetTheme(theme);
  }
}

content::WebContents* FocusedDevTools() {
  for (const auto& [page, window] : All()) {
    content::RenderWidgetHostView* view =
        window->screens()->GetRenderWidgetHostView();
    if (view && view->HasFocus()) {
      return window->screens();
    }
  }
  return nullptr;
}

bool IsDevToolsWindow(content::WebContents* contents) {
  for (const auto& [page, window] : All()) {
    if (window->screens() == contents) {
      return true;
    }
  }
  return false;
}

}  // namespace project_b
