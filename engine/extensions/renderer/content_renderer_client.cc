#include "project_b/engine/extensions/renderer/content_renderer_client.h"

#include "project_b/engine/common/worlds.h"
#include "project_b/engine/extensions/renderer/api_provider.h"

#include "base/command_line.h"
#include "base/memory/raw_ptr.h"
#include "content/public/common/isolated_world_ids.h"
#include "content/public/renderer/render_frame.h"
#include "content/public/renderer/render_frame_observer.h"
#include "extensions/common/constants.h"
#include "extensions/common/mojom/api_permission_id.mojom-shared.h"
#include "extensions/common/mojom/context_type.mojom-shared.h"
#include "extensions/common/switches.h"
#include "extensions/renderer/api/core_extensions_renderer_api_provider.h"
#include "extensions/renderer/dispatcher.h"
#include "extensions/renderer/extensions_renderer_client.h"
#include "extensions/renderer/script_context.h"
#include "extensions/renderer/script_context_set.h"
#include "services/service_manager/public/cpp/binder_registry.h"
#include "url/gurl.h"
#include "third_party/blink/public/platform/web_content_settings_client.h"
#include "third_party/blink/public/platform/web_string.h"
#include "third_party/blink/public/platform/web_runtime_features.h"
#include "third_party/blink/public/web/web_document.h"
#include "third_party/blink/public/web/web_local_frame.h"
#include "third_party/blink/public/web/web_security_policy.h"

namespace project_b {

namespace {

class ExtensionsHooks : public extensions::ExtensionsRendererClient {
 public:
  ExtensionsHooks() { extensions::ExtensionsRendererClient::Set(this); }
  ~ExtensionsHooks() override {
    extensions::ExtensionsRendererClient::Set(nullptr);
  }

 private:
  bool IsIncognitoProcess() const override { return false; }
  // Content scripts get the isolated worlds after the ones that are ours.
  int GetLowestIsolatedWorldId() const override { return kFirstExtensionWorld; }
};

// The Chrome Web Store's page in Project B's words: its Add and Remove button names
// Project B, and the banner telling the visitor to switch to Chrome is gone. The button
// is found by the class the store's markup gives it from the first paint; once the
// store's script runs, the Remove state carries a name of its own (jsname).
constexpr char kWebStoreHost[] = "chromewebstore.google.com";
constexpr char kWebStoreCss[] = R"css(
button[data-idom-class=Bd8P3] > span[jsname=V67aGc] { font-size: 0; }
button[data-idom-class=Bd8P3] > span[jsname=V67aGc]::after { content: "Add to Project B"; font-size: 14px; }
button[data-idom-class=Bd8P3][jsname=ajZLRd] > span[jsname=V67aGc]::after { content: "Remove from Project B"; }
.xX710b:has(button[jsname=oGfC5c]) { display: none; }
)css";
// The Mojo interfaces //extensions offers the browser from a frame. It adds them to
// this registry when the frame is made, and content asks here when the browser binds
// one. It lives and dies with its frame.
class FrameInterfaces : public content::RenderFrameObserver {
 public:
  explicit FrameInterfaces(content::RenderFrame* render_frame)
      : content::RenderFrameObserver(render_frame) {}

  service_manager::BinderRegistry* registry() { return &registry_; }

 private:
  void OnInterfaceRequestForFrame(
      const std::string& interface_name,
      mojo::ScopedMessagePipeHandle* interface_pipe) override {
    registry_.TryBindInterface(interface_name, interface_pipe);
  }
  void OnDestruct() override { delete this; }

  service_manager::BinderRegistry registry_;
};

// Whether the script running now may use the clipboard without a press: an extension's page or
// content script with clipboardRead or clipboardWrite, by Chrome's rules
// (chrome/renderer/chrome_content_settings_agent_delegate.cc). Everything else blink asks here
// has the answer it has with nobody to ask. It lives and dies with its frame.
class ClipboardAccess : public content::RenderFrameObserver,
                        public blink::WebContentSettingsClient {
 public:
  ClipboardAccess(content::RenderFrame* render_frame,
                  extensions::Dispatcher* dispatcher)
      : content::RenderFrameObserver(render_frame), dispatcher_(dispatcher) {
    render_frame->GetWebFrame()->SetContentSettingsClient(this);
  }

 private:
  bool AllowReadFromClipboard() override {
    extensions::ScriptContext* context =
        dispatcher_->script_context_set().GetCurrent();
    return context &&
           context->HasAPIPermission(
               extensions::mojom::APIPermissionID::kClipboardRead);
  }
  // Every extension's own page may write, as it always could in Chrome.
  bool AllowWriteToClipboard() override {
    extensions::ScriptContext* context =
        dispatcher_->script_context_set().GetCurrent();
    return context &&
           (context->effective_context_type() ==
                extensions::mojom::ContextType::kPrivilegedExtension ||
            context->HasAPIPermission(
                extensions::mojom::APIPermissionID::kClipboardWrite));
  }
  void OnDestruct() override { delete this; }

  const raw_ptr<extensions::Dispatcher> dispatcher_;
};

}  // namespace

ContentRendererClient::ContentRendererClient() = default;
ContentRendererClient::~ContentRendererClient() = default;

// An extension's service worker has navigator.clipboard, to copy with, as in Chrome.
void ContentRendererClient::
    SetRuntimeFeaturesDefaultsBeforeBlinkInitialization() {
  RendererClient::SetRuntimeFeaturesDefaultsBeforeBlinkInitialization();
  if (base::CommandLine::ForCurrentProcess()->HasSwitch(
          extensions::switches::kExtensionProcess)) {
    blink::WebRuntimeFeatures::EnableClipboardOnExtensionServiceWorker(true);
  }
}

void ContentRendererClient::RenderThreadStarted() {
  RendererClient::RenderThreadStarted();
  extensions_ = std::make_unique<ExtensionsHooks>();
  extensions_->AddAPIProvider(
      std::make_unique<extensions::CoreExtensionsRendererAPIProvider>());
  extensions_->AddAPIProvider(std::make_unique<RendererAPIProvider>());
  extensions_->RenderThreadStarted();
  blink::WebSecurityPolicy::RegisterURLSchemeAsExtension(
      blink::WebString::FromAscii(extensions::kExtensionScheme));
  blink::WebSecurityPolicy::RegisterURLSchemeAsCodeCacheWithHashing(
      blink::WebString::FromAscii(extensions::kExtensionScheme));
}

void ContentRendererClient::RenderFrameCreated(
    content::RenderFrame* render_frame) {
  RendererClient::RenderFrameCreated(render_frame);
  extensions_->RenderFrameCreated(
      render_frame, (new FrameInterfaces(render_frame))->registry());
  new ClipboardAccess(render_frame, extensions_->dispatcher());
}

void ContentRendererClient::WebViewCreated(blink::WebView* web_view,
                                           bool was_created_by_renderer,
                                           const url::Origin* outermost_origin) {
  extensions_->WebViewCreated(web_view, outermost_origin);
}

void ContentRendererClient::RunScriptsAtDocumentStart(
    content::RenderFrame* render_frame) {
  blink::WebLocalFrame* frame = render_frame->GetWebFrame();
  if (render_frame->IsMainFrame() &&
      GURL(frame->GetDocument().Url()).host() == kWebStoreHost) {
    frame->GetDocument().InsertStyleSheet(
        blink::WebString::FromUtf8(kWebStoreCss));
  }
  extensions_->RunScriptsAtDocumentStart(render_frame);
  RendererClient::RunScriptsAtDocumentStart(render_frame);
}

void ContentRendererClient::RunScriptsAtDocumentEnd(
    content::RenderFrame* render_frame) {
  extensions_->RunScriptsAtDocumentEnd(render_frame);
  RendererClient::RunScriptsAtDocumentEnd(render_frame);
}

void ContentRendererClient::RunScriptsAtDocumentIdle(
    content::RenderFrame* render_frame) {
  extensions_->RunScriptsAtDocumentIdle(render_frame);
}

void ContentRendererClient::WillSendRequest(
    blink::WebLocalFrame* frame,
    ui::PageTransition transition_type,
    const blink::WebURL& upstream_url,
    const blink::WebURL& target_url,
    const net::SiteForCookies& site_for_cookies,
    const url::Origin* initiator_origin,
    GURL* new_url) {
  extensions_->WillSendRequest(frame, transition_type, upstream_url, target_url,
                               site_for_cookies, initiator_origin, new_url);
}

bool ContentRendererClient::AllowPopup() {
  return extensions_->AllowPopup();
}

bool ContentRendererClient::ShouldNotifyServiceWorkerOnWebSocketActivity(
    v8::Local<v8::Context> context) {
  return extensions::Dispatcher::ShouldNotifyServiceWorkerOnWebSocketActivity(
      context);
}

void ContentRendererClient::DidInitializeServiceWorkerContextOnWorkerThread(
    blink::WebServiceWorkerContextProxy* context_proxy,
    const GURL& service_worker_scope,
    const GURL& script_url) {
  extensions_->dispatcher()->DidInitializeServiceWorkerContextOnWorkerThread(
      context_proxy, service_worker_scope, script_url);
}

void ContentRendererClient::WillEvaluateServiceWorkerOnWorkerThread(
    blink::WebServiceWorkerContextProxy* context_proxy,
    v8::Local<v8::Context> v8_context,
    int64_t service_worker_version_id,
    const GURL& service_worker_scope,
    const GURL& script_url,
    const blink::ServiceWorkerToken& service_worker_token) {
  extensions_->dispatcher()->WillEvaluateServiceWorkerOnWorkerThread(
      context_proxy, v8_context, service_worker_version_id,
      service_worker_scope, script_url, service_worker_token);
}

void ContentRendererClient::DidStartServiceWorkerContextOnWorkerThread(
    int64_t service_worker_version_id,
    const GURL& service_worker_scope,
    const GURL& script_url,
    const blink::ServiceWorkerToken& service_worker_token) {
  extensions_->dispatcher()->DidStartServiceWorkerContextOnWorkerThread(
      service_worker_version_id, service_worker_scope, script_url,
      service_worker_token);
}

void ContentRendererClient::WillDestroyServiceWorkerContextOnWorkerThread(
    v8::Local<v8::Context> context,
    int64_t service_worker_version_id,
    const GURL& service_worker_scope,
    const GURL& script_url,
    const blink::ServiceWorkerToken& service_worker_token) {
  extensions_->dispatcher()->WillDestroyServiceWorkerContextOnWorkerThread(
      context, service_worker_version_id, service_worker_scope, script_url,
      service_worker_token);
}

}  // namespace project_b
