#include "project_b/engine/extensions/browser/web_navigation.h"

#include <memory>
#include <string>
#include <utility>

#include "base/functional/bind.h"
#include "base/memory/ptr_util.h"
#include "base/task/sequenced_task_runner.h"
#include "base/time/time.h"
#include "content/public/browser/document_user_data.h"
#include "content/public/browser/navigation_controller.h"
#include "content/public/browser/navigation_handle.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/render_process_host.h"
#include "content/public/browser/web_contents.h"
#include "extensions/browser/event_router.h"
#include "extensions/browser/extension_api_frame_id_map.h"
#include "extensions/common/api/extension_types.h"
#include "extensions/common/event_args.h"
#include "extensions/common/mojom/event_dispatcher.mojom.h"
#include "net/base/net_errors.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/hooks.h"
#include "ui/base/page_transition_types.h"
#include "ui/base/window_open_disposition.h"
#include "url/gurl.h"
#include "url/url_constants.h"

namespace project_b {

namespace {

using FrameIds = extensions::ExtensionApiFrameIdMap;

// Whether an extension hears of this address. Not our own pages', nor another extension's.
bool IsTold(const GURL& url) {
  return url.SchemeIsHTTPOrHTTPS() || url.SchemeIsFile() ||
         url.SchemeIsFileSystem() || url.SchemeIs(url::kDataScheme) ||
         url.SchemeIs(url::kJavaScriptScheme) || url.IsAboutBlank() ||
         url.IsAboutSrcdoc();
}

// How far a frame's document has come.
struct FrameState : public content::DocumentUserData<FrameState> {
  explicit FrameState(content::RenderFrameHost* frame)
      : content::DocumentUserData<FrameState>(frame) {}

  bool is_told() const { return !failed && IsTold(url); }

  GURL url;
  bool loading = false;
  bool parsing = false;
  bool failed = false;

  DOCUMENT_USER_DATA_KEY_DECL();
};
DOCUMENT_USER_DATA_KEY_IMPL(FrameState);

// The page that opened a tab, kept with the tab's contents until it is one.
const void* const kOpenedKey = &kOpenedKey;
struct Opened : public base::SupportsUserData::Data {
  base::DictValue details;
};

double Now() {
  return base::Time::Now().InMillisecondsFSinceUnixEpoch();
}

// Tells every extension that listens, by its filters on the address.
void Send(content::WebContents* contents,
          extensions::events::HistogramValue number,
          const std::string& event,
          base::DictValue details) {
  extensions::EventRouter* router =
      extensions::EventRouter::Get(contents->GetBrowserContext());
  if (!router || !router->HasEventListener(event)) {
    return;
  }
  auto filter = extensions::mojom::EventFilteringInfo::New();
  filter->url = GURL(*details.FindString("url"));
  auto args = base::MakeRefCounted<extensions::EventArgs>();
  args->data.Append(std::move(details));
  auto message = std::make_unique<extensions::Event>(
      number, event, std::move(args), contents->GetBrowserContext());
  message->filter_info = std::move(filter);
  router->BroadcastEvent(std::move(message));
}

// What every event and answer says of a frame, from its host or from a navigation in it.
template <typename T>
base::DictValue Details(content::WebContents* contents,
                        T* frame,
                        content::RenderFrameHost* parent,
                        const GURL& url) {
  base::DictValue details;
  details.Set("tabId", static_cast<int>(hooks::TabOf(contents)));
  details.Set("url", url.spec());
  details.Set("frameId", FrameIds::GetFrameId(frame));
  details.Set("parentFrameId", FrameIds::GetParentFrameId(frame));
  if (parent) {
    details.Set("parentDocumentId", FrameIds::GetDocumentId(parent).ToString());
  }
  details.Set("frameType", ToString(FrameIds::GetFrameType(frame)));
  details.Set("documentLifecycle",
              ToString(FrameIds::GetDocumentLifecycle(frame)));
  details.Set("processId", -1);
  details.Set("timeStamp", Now());
  return details;
}

base::DictValue Details(content::NavigationHandle* handle) {
  return Details(handle->GetWebContents(), handle,
                 handle->GetParentFrameOrOuterDocument(), handle->GetURL());
}

base::DictValue Details(content::RenderFrameHost* frame, const GURL& url) {
  base::DictValue details =
      Details(content::WebContents::FromRenderFrameHost(frame), frame,
              frame->GetParentOrOuterDocument(), url);
  details.Set("processId", frame->GetProcess()->GetDeprecatedID());
  details.Set("documentId", FrameIds::GetDocumentId(frame).ToString());
  return details;
}

void SendCompleted(content::WebContents* contents,
                   content::RenderFrameHost* frame,
                   const GURL& url) {
  Send(contents, extensions::events::WEB_NAVIGATION_ON_COMPLETED,
       "webNavigation.onCompleted", Details(frame, url));
}

// A frame as getFrame and getAllFrames answer it, or nothing for one nobody is told of.
std::optional<base::DictValue> Answer(content::RenderFrameHost* frame) {
  FrameState* state =
      frame ? FrameState::GetForCurrentDocument(frame) : nullptr;
  if (!state || !IsTold(state->url)) {
    return std::nullopt;
  }
  base::DictValue details = Details(frame, state->url);
  details.Remove("tabId");
  details.Remove("timeStamp");
  details.Set("errorOccurred", state->failed);
  return details;
}

}  // namespace

WebNavigation::WebNavigation(content::WebContents* web_contents)
    : content::WebContentsObserver(web_contents),
      content::WebContentsUserData<WebNavigation>(*web_contents) {
  if (auto* opened =
          static_cast<Opened*>(web_contents->GetUserData(kOpenedKey))) {
    opened_ = std::move(opened->details);
    web_contents->RemoveUserData(kOpenedKey);
    FlushSoon();
  }
}

WebNavigation::~WebNavigation() = default;

void WebNavigation::RenderFrameDeleted(content::RenderFrameHost* frame) {
  FrameState* state = FrameState::GetForCurrentDocument(frame);
  if (state && state->is_told() && state->loading) {
    SendError(frame, state->url, net::ERR_ABORTED);
    state->failed = true;
  }
}

// The old document and its frames are going: one still loading never will.
void WebNavigation::RenderFrameHostChanged(content::RenderFrameHost* old_host,
                                           content::RenderFrameHost* new_host) {
  if (!old_host) {
    return;
  }
  old_host->ForEachRenderFrameHost([this](content::RenderFrameHost* frame) {
    if (FrameState::GetForCurrentDocument(frame)) {
      RenderFrameDeleted(frame);
      FrameState::DeleteForCurrentDocument(frame);
    }
  });
}

void WebNavigation::DidStartNavigation(content::NavigationHandle* handle) {
  if (handle->IsSameDocument() || !IsTold(handle->GetURL())) {
    return;
  }
  Flush();
  base::DictValue details = Details(handle);
  if (web_contents()->GetController().IsInitialNavigation()) {
    // The page that opened this tab hears of it only once the load has begun.
    first_ = std::move(details);
    FlushSoon();
    return;
  }
  Send(web_contents(), extensions::events::WEB_NAVIGATION_ON_BEFORE_NAVIGATE,
       "webNavigation.onBeforeNavigate", std::move(details));
}

void WebNavigation::DidFinishNavigation(content::NavigationHandle* handle) {
  Flush();
  content::RenderFrameHost* frame =
      handle->HasCommitted() ? handle->GetRenderFrameHost() : nullptr;
  const GURL& url = handle->GetURL();
  const bool failed = !frame || handle->IsErrorPage();
  GURL before;
  if (frame) {
    FrameState* state = FrameState::GetOrCreateForCurrentDocument(frame);
    before = state->url;
    state->url = url;
    state->failed = failed;
    if (!handle->IsSameDocument() && !handle->IsServedFromBackForwardCache()) {
      state->loading = state->parsing = true;
    }
  }
  if (!IsTold(url)) {
    return;
  }
  if (failed) {
    base::DictValue details = Details(handle);
    const int code = handle->GetNetErrorCode();
    details.Set("error", net::ErrorToString(code != net::OK ? code
                                                            : net::ERR_ABORTED));
    details.Set("documentId", FrameIds::GetDocumentId(handle).ToString());
    Send(web_contents(), extensions::events::WEB_NAVIGATION_ON_ERROR_OCCURRED,
         "webNavigation.onErrorOccurred", std::move(details));
    return;
  }

  base::DictValue details = Details(frame, url);
  const ui::PageTransition transition = handle->GetPageTransition();
  // Its old name, which extensions know.
  details.Set("transitionType",
              ui::PageTransitionCoreTypeIs(transition,
                                           ui::PAGE_TRANSITION_AUTO_TOPLEVEL)
                  ? "start_page"
                  : ui::PageTransitionGetCoreTransitionString(transition));
  base::ListValue qualifiers;
  if (transition & ui::PAGE_TRANSITION_CLIENT_REDIRECT) {
    qualifiers.Append("client_redirect");
  }
  if (handle->WasServerRedirect() ||
      (transition & ui::PAGE_TRANSITION_SERVER_REDIRECT)) {
    qualifiers.Append("server_redirect");
  }
  if (transition & ui::PAGE_TRANSITION_FORWARD_BACK) {
    qualifiers.Append("forward_back");
  }
  if (transition & ui::PAGE_TRANSITION_FROM_ADDRESS_BAR) {
    qualifiers.Append("from_address_bar");
  }
  details.Set("transitionQualifiers", std::move(qualifiers));
  if (!handle->IsSameDocument()) {
    Send(web_contents(), extensions::events::WEB_NAVIGATION_ON_COMMITTED,
         "webNavigation.onCommitted", std::move(details));
  } else if (before != url && before.EqualsIgnoringRef(url)) {
    Send(web_contents(),
         extensions::events::WEB_NAVIGATION_ON_REFERENCE_FRAGMENT_UPDATED,
         "webNavigation.onReferenceFragmentUpdated", std::move(details));
  } else {
    Send(web_contents(),
         extensions::events::WEB_NAVIGATION_ON_HISTORY_STATE_UPDATED,
         "webNavigation.onHistoryStateUpdated", std::move(details));
  }
  if (handle->IsServedFromBackForwardCache()) {
    SendCompleted(web_contents(), frame, url);
  }
}

void WebNavigation::DOMContentLoaded(content::RenderFrameHost* frame) {
  FrameState* state = FrameState::GetForCurrentDocument(frame);
  if (!state || !state->is_told()) {
    return;
  }
  state->parsing = false;
  Send(web_contents(), extensions::events::WEB_NAVIGATION_ON_DOM_CONTENT_LOADED,
       "webNavigation.onDOMContentLoaded", Details(frame, state->url));
  // The load can be over by now, and onCompleted always comes after this.
  if (!state->loading) {
    SendCompleted(web_contents(), frame, state->url);
  }
}

void WebNavigation::DidFinishLoad(content::RenderFrameHost* frame,
                                  const GURL& validated_url) {
  FrameState* state = FrameState::GetForCurrentDocument(frame);
  if (!state) {
    return;
  }
  state->loading = false;
  // Another load can have begun before this one was over.
  if (state->is_told() && state->url == validated_url && !state->parsing) {
    SendCompleted(web_contents(), frame, state->url);
  }
}

void WebNavigation::DidFailLoad(content::RenderFrameHost* frame,
                                const GURL& validated_url,
                                int error_code) {
  FrameState* state = FrameState::GetForCurrentDocument(frame);
  if (!state) {
    return;
  }
  if (state->is_told()) {
    SendError(frame, state->url, error_code);
  }
  state->failed = true;
}

void WebNavigation::DidOpenRequestedURL(content::WebContents* new_contents,
                                        content::RenderFrameHost* source,
                                        const GURL& url,
                                        const content::Referrer& referrer,
                                        WindowOpenDisposition disposition,
                                        ui::PageTransition transition,
                                        bool started_from_context_menu,
                                        bool renderer_initiated) {
  FrameState* state = FrameState::GetForCurrentDocument(source);
  if (!new_contents || new_contents == web_contents() || !state ||
      !state->is_told()) {
    return;
  }
  base::DictValue details;
  details.Set("sourceTabId", static_cast<int>(hooks::TabOf(web_contents())));
  details.Set("sourceProcessId", source->GetProcess()->GetDeprecatedID());
  details.Set("sourceFrameId", FrameIds::GetFrameId(source));
  details.Set("url", url.possibly_invalid_spec());
  if (WebNavigation* opened = FromWebContents(new_contents)) {
    opened->opened_ = std::move(details);
    opened->Flush();
    return;
  }
  // window.open's: content makes it before it is a tab.
  auto data = std::make_unique<Opened>();
  data->details = std::move(details);
  new_contents->SetUserData(kOpenedKey, std::move(data));
}

void WebNavigation::Flush() {
  if (opened_) {
    base::DictValue details = *std::exchange(opened_, std::nullopt);
    details.Set("tabId", static_cast<int>(hooks::TabOf(web_contents())));
    details.Set("timeStamp", Now());
    Send(web_contents(),
         extensions::events::WEB_NAVIGATION_ON_CREATED_NAVIGATION_TARGET,
         "webNavigation.onCreatedNavigationTarget", std::move(details));
  }
  if (first_) {
    Send(web_contents(), extensions::events::WEB_NAVIGATION_ON_BEFORE_NAVIGATE,
         "webNavigation.onBeforeNavigate",
         *std::exchange(first_, std::nullopt));
  }
}

void WebNavigation::FlushSoon() {
  base::SequencedTaskRunner::GetCurrentDefault()->PostTask(
      FROM_HERE,
      base::BindOnce(&WebNavigation::Flush, weak_factory_.GetWeakPtr()));
}

void WebNavigation::SendError(content::RenderFrameHost* frame,
                              const GURL& url,
                              int code) {
  base::DictValue details = Details(frame, url);
  details.Set("error", net::ErrorToString(code));
  Send(web_contents(), extensions::events::WEB_NAVIGATION_ON_ERROR_OCCURRED,
       "webNavigation.onErrorOccurred", std::move(details));
}

WEB_CONTENTS_USER_DATA_KEY_IMPL(WebNavigation);

// getFrame({tabId, frameId}) or getFrame({documentId}), or both, which have to agree. A frame
// that isn't there is null.
ExtensionFunction::ResponseAction WebNavigationGetFrameFunction::Run() {
  EXTENSION_FUNCTION_VALIDATE(!args().empty() && args()[0].is_dict());
  const base::DictValue& details = args()[0].GetDict();
  const std::optional<int> tab = details.FindInt("tabId");
  const std::optional<int> frame_id = details.FindInt("frameId");
  content::RenderFrameHost* frame = nullptr;
  if (const std::string* document = details.FindString("documentId")) {
    const FrameIds::DocumentId id = FrameIds::DocumentIdFromString(*document);
    if (!id) {
      return RespondNow(Error("Invalid documentId."));
    }
    frame = FrameIds::Get()->GetRenderFrameHostByDocumentId(id);
    const int64_t in =
        frame ? hooks::TabOf(content::WebContents::FromRenderFrameHost(frame))
              : 0;
    if (in <= 0 || (tab && *tab != in) ||
        (frame_id && *frame_id != FrameIds::GetFrameId(frame))) {
      frame = nullptr;
    }
  } else if (tab && frame_id) {
    content::WebContents* contents = Engine::Get()->WebTabContents(*tab);
    frame = contents ? FrameIds::GetRenderFrameHostById(contents, *frame_id)
                     : nullptr;
  } else {
    return RespondNow(
        Error("Either documentId or both tabId and frameId must be specified."));
  }
  std::optional<base::DictValue> answer = Answer(frame);
  if (!answer) {
    return RespondNow(WithArguments(base::Value()));
  }
  answer->Remove("processId");
  answer->Remove("frameId");
  return RespondNow(WithArguments(std::move(*answer)));
}

// getAllFrames({tabId}), or null for a tab that isn't there.
ExtensionFunction::ResponseAction WebNavigationGetAllFramesFunction::Run() {
  EXTENSION_FUNCTION_VALIDATE(!args().empty() && args()[0].is_dict());
  const std::optional<int> tab = args()[0].GetDict().FindInt("tabId");
  EXTENSION_FUNCTION_VALIDATE(tab);
  content::WebContents* contents = Engine::Get()->WebTabContents(*tab);
  if (!contents) {
    return RespondNow(WithArguments(base::Value()));
  }
  base::ListValue frames;
  contents->ForEachRenderFrameHostWithAction(
      [contents, &frames](content::RenderFrameHost* frame) {
        using Action = content::RenderFrameHost::FrameIterationAction;
        if (content::WebContents::FromRenderFrameHost(frame) != contents ||
            frame->IsInLifecycleState(content::RenderFrameHost::LifecycleState::
                                          kInBackForwardCache)) {
          return Action::kSkipChildren;
        }
        if (std::optional<base::DictValue> answer = Answer(frame)) {
          frames.Append(std::move(*answer));
        }
        return Action::kContinue;
      });
  return RespondNow(WithArguments(std::move(frames)));
}

}  // namespace project_b
