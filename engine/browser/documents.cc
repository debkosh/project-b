#include "project_b/engine/browser/documents.h"

#include <utility>

#include "base/feature_list.h"
#include "base/containers/span.h"
#include "base/functional/bind.h"
#include "base/memory/raw_ptr.h"
#include "base/memory/self_deleting.h"
#include "base/memory/weak_ptr.h"
#include "base/strings/utf_string_conversions.h"
#include "base/task/sequenced_task_runner.h"
#include "base/uuid.h"
#include "components/js_injection/browser/js_communication_host.h"
#include "components/js_injection/browser/web_message.h"
#include "components/js_injection/browser/web_message_host.h"
#include "components/js_injection/browser/web_message_host_factory.h"
#include "components/js_injection/browser/web_message_reply_proxy.h"
#include "content/public/browser/browser_context.h"
#include "content/public/browser/navigation_controller.h"
#include "content/public/browser/navigation_handle.h"
#include "content/public/browser/navigation_throttle.h"
#include "content/public/browser/navigation_throttle_registry.h"
#include "content/public/browser/page.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/site_instance.h"
#include "content/public/browser/storage_partition.h"
#include "content/public/browser/storage_partition_config.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_observer.h"
#include "content/public/browser/web_contents_user_data.h"
#include "content/public/common/isolated_world_ids.h"
#include "mojo/public/cpp/base/big_buffer.h"
#include "mojo/public/cpp/bindings/remote.h"
#include "mojo/public/cpp/system/data_pipe.h"
#include "mojo/public/cpp/system/data_pipe_producer.h"
#include "mojo/public/cpp/system/string_data_source.h"
#include "net/base/net_errors.h"
#include "net/http/http_response_headers.h"
#include "project_b/engine/browser/hooks.h"
#include "services/network/public/cpp/connection_allowlist.h"
#include "services/network/public/cpp/features.h"
#include "services/network/public/cpp/resource_request.h"
#include "services/network/public/cpp/self_deleting_url_loader_factory.h"
#include "services/network/public/cpp/url_loader_completion_status.h"
#include "services/network/public/mojom/url_loader.mojom.h"
#include "services/network/public/mojom/url_response_head.mojom.h"
#include "url/gurl.h"
#include "url/origin.h"

namespace project_b {
namespace documents {

namespace {

// The page's own address, which only a document's tab answers.
constexpr char kScheme[] = "project-b-document";
constexpr char kPage[] = "project-b-document:viewer";
// What the page finds its messages under, in its window.
constexpr char16_t kPort[] = u"documentHost";
// The name every document's storage has, beside an id of its own.
constexpr char kStorage[] = "document";
// The longest text the page may send. Its longest is a file's contents list.
constexpr size_t kLongest = 1 << 20;

// Whether what must hold the page does: no address allowed, WebRTC held with it, and no origin.
// Asked of what the browser enforces, not of what was sent.
bool Sealed(content::RenderFrameHost& frame) {
  if (!base::FeatureList::IsEnabled(network::features::kConnectionAllowlists)) {
    return false;
  }
  const auto& allowed = frame.GetConnectionAllowlists().enforced;
  return allowed && allowed->allowlist.empty() && !allowed->match_response_origin &&
         allowed->webrtc_behavior ==
             network::ConnectionAllowlist::WebRtcBehavior::kBlock &&
         frame.GetLastCommittedOrigin().opaque();
}

class Document : public content::WebContentsUserData<Document>,
                 public content::WebContentsObserver {
 public:
  Document(content::WebContents* contents, std::string page)
      : content::WebContentsUserData<Document>(*contents),
        content::WebContentsObserver(contents),
        page_(std::move(page)),
        messages_(contents) {
    messages_.AddWebMessageHostFactory(std::make_unique<Factory>(weak_.GetWeakPtr()), kPort,
                                       {"*"}, content::ISOLATED_WORLD_ID_GLOBAL);
  }

  // Chromium refuses the page's own way to another address before it asks a throttle, and
  // shows an error page for it in place of the file. With this it shows none.
  void DidStartNavigation(content::NavigationHandle* handle) override {
    if (handle->IsRendererInitiated()) {
      handle->SetSilentlyIgnoreErrors();
    }
  }

  // One page's messages, from its first to its end. A page that isn't sealed is told so, and
  // the app never hears of it, so no file reaches it. Each message is taken in a task of its
  // own: as the first one comes, the component posts the binding of the way back to the page,
  // and an answer sent before that is lost.
  class Host : public js_injection::WebMessageHost {
   public:
    Host(base::WeakPtr<Document> document, js_injection::WebMessageReplyProxy* proxy)
        : document_(std::move(document)),
          proxy_(proxy),
          sealed_(Sealed(proxy->GetPage().GetMainDocument())) {
      if (sealed_) {
        document_->proxy_ = proxy_;
      }
    }
    ~Host() override {
      if (document_ && document_->proxy_ == proxy_) {
        document_->proxy_ = nullptr;
      }
    }

    void OnPostMessage(std::unique_ptr<js_injection::WebMessage> message) override {
      base::SequencedTaskRunner::GetCurrentDefault()->PostTask(
          FROM_HERE, base::BindOnce(&Host::Take, weak_.GetWeakPtr(), std::move(message)));
    }

   private:
    void Take(std::unique_ptr<js_injection::WebMessage> message) {
      if (!document_) {
        return;
      }
      if (!sealed_) {
        proxy_->PostWebMessage(std::u16string(u"{\"t\":\"unsealed\"}"));
        return;
      }
      hooks::Args args;
      args.Int(hooks::TabOf(&document_->GetWebContents()));
      if (auto* text = std::get_if<std::u16string>(&message->message)) {
        if (text->size() > kLongest) {
          return;
        }
        args.Bool(false);
        args.Str(base::UTF16ToUTF8(*text));
      } else if (auto* bytes =
                     std::get_if<std::unique_ptr<blink::WebMessageArrayBufferPayload>>(
                         &message->message)) {
        std::string copy((*bytes)->GetLength(), '\0');
        (*bytes)->CopyInto(base::as_writable_byte_span(copy));
        args.Bool(true);
        args.Str(std::move(copy));
      } else {
        return;
      }
      args.Int(document_->presses_);
      hooks::Fire(PB_EVENT_DOCUMENT_MESSAGE, args);
    }

    const base::WeakPtr<Document> document_;
    const raw_ptr<js_injection::WebMessageReplyProxy> proxy_;
    const bool sealed_;
    base::WeakPtrFactory<Host> weak_{this};
  };

  // The component owns its factory, and this owns the component, so it hands out one that
  // points back.
  class Factory : public js_injection::WebMessageHostFactory {
   public:
    explicit Factory(base::WeakPtr<Document> document) : document_(std::move(document)) {}
    base::WeakPtr<js_injection::WebMessageHostFactory> GetWeakPtr() override {
      return weak_.GetWeakPtr();
    }
    std::unique_ptr<js_injection::WebMessageHost> CreateHost(
        const std::string& top_level_origin,
        const std::string& origin,
        bool is_main_frame,
        js_injection::WebMessageReplyProxy* proxy) override {
      return is_main_frame && document_ ? std::make_unique<Host>(document_, proxy) : nullptr;
    }

   private:
    const base::WeakPtr<Document> document_;
    base::WeakPtrFactory<js_injection::WebMessageHostFactory> weak_{this};
  };

  const std::string page_;
  std::string url_;
  int64_t presses_ = 0;
  bool loading_ = false;
  raw_ptr<js_injection::WebMessageReplyProxy> proxy_ = nullptr;
  js_injection::JsCommunicationHost messages_;

  WEB_CONTENTS_USER_DATA_KEY_DECL();
  base::WeakPtrFactory<Document> weak_{this};
};

WEB_CONTENTS_USER_DATA_KEY_IMPL(Document);

Document* Of(content::WebContents* contents) {
  return contents ? Document::FromWebContents(contents) : nullptr;
}

// Lets through the one navigation each Load starts, and no other: a page's, a frame's, a reload or a
// step in history.
class Throttle : public content::NavigationThrottle {
 public:
  explicit Throttle(content::NavigationThrottleRegistry& registry)
      : content::NavigationThrottle(registry) {}
  const char* GetNameForLogging() override { return "project_b::documents::Throttle"; }

  ThrottleCheckResult WillStartRequest() override {
    content::NavigationHandle* handle = navigation_handle();
    Document* document = Of(handle->GetWebContents());
    if (document->loading_ && !handle->IsRendererInitiated() &&
        handle->IsInPrimaryMainFrame() && handle->GetURL() == GURL(kPage)) {
      document->loading_ = false;
      return PROCEED;
    }
    return CANCEL_AND_IGNORE;
  }
  ThrottleCheckResult WillRedirectRequest() override { return CANCEL_AND_IGNORE; }
  // about:blank and a page in an attribute, which nothing is asked for.
  ThrottleCheckResult WillCommitWithoutUrlLoader() override {
    return navigation_handle()->IsSameDocument() ? PROCEED : CANCEL_AND_IGNORE;
  }
};

// Answers one navigation with the viewer, and the headers that hold it.
class Loader : public network::SelfDeletingURLLoaderFactory {
 public:
  Loader(std::string page,
         mojo::PendingReceiver<network::mojom::URLLoaderFactory> receiver,
         base::SelfDeletingPassKey key)
      : network::SelfDeletingURLLoaderFactory(std::move(receiver), key),
        page_(std::move(page)) {}

 private:
  ~Loader() override = default;

  struct Write {
    mojo::Remote<network::mojom::URLLoaderClient> client;
    std::string page;
    std::unique_ptr<mojo::DataPipeProducer> producer;
  };

  void CreateLoaderAndStart(
      mojo::PendingReceiver<network::mojom::URLLoader> loader,
      int32_t request_id,
      uint32_t options,
      const network::ResourceRequest& request,
      mojo::PendingRemote<network::mojom::URLLoaderClient> pending,
      const net::MutableNetworkTrafficAnnotationTag& annotation) override {
    mojo::Remote<network::mojom::URLLoaderClient> client(std::move(pending));
    mojo::ScopedDataPipeProducerHandle producer;
    mojo::ScopedDataPipeConsumerHandle consumer;
    if (request.url != GURL(kPage) ||
        mojo::CreateDataPipe(nullptr, producer, consumer) != MOJO_RESULT_OK) {
      client->OnComplete(network::URLLoaderCompletionStatus(net::ERR_FAILED));
      return;
    }
    auto head = network::mojom::URLResponseHead::New();
    head->mime_type = "text/html";
    head->charset = "utf-8";
    head->headers = net::HttpResponseHeaders::Builder(net::HttpVersion(1, 1), "200 OK")
                        .AddHeader("Content-Type", "text/html; charset=utf-8")
                        .AddHeader("Connection-Allowlist", "()")
                        .AddHeader("Content-Security-Policy", "sandbox allow-scripts")
                        .Build();
    client->OnReceiveResponse(std::move(head), std::move(consumer), std::nullopt);
    auto write = std::make_unique<Write>();
    write->client = std::move(client);
    write->page = page_;
    write->producer = std::make_unique<mojo::DataPipeProducer>(std::move(producer));
    mojo::DataPipeProducer* to = write->producer.get();
    auto source = std::make_unique<mojo::StringDataSource>(
        write->page,
        mojo::StringDataSource::AsyncWritingMode::STRING_STAYS_VALID_UNTIL_COMPLETION);
    to->Write(std::move(source),
              base::BindOnce(
                  [](std::unique_ptr<Write> write, MojoResult result) {
                    write->client->OnComplete(network::URLLoaderCompletionStatus(
                        result == MOJO_RESULT_OK ? net::OK : net::ERR_FAILED));
                  },
                  std::move(write)));
  }

  const std::string page_;
};

}  // namespace

std::unique_ptr<content::WebContents> Create(content::BrowserContext* context,
                                             std::string page) {
  content::WebContents::CreateParams params(context);
  // A process never serves two storages, so with a storage nobody else has comes a process
  // nobody else is in.
  params.site_instance = content::SiteInstance::CreateForFixedStoragePartition(
      context, GURL(),
      content::StoragePartitionConfig::Create(
          context, kStorage, base::Uuid::GenerateRandomV4().AsLowercaseString(),
          /*in_memory=*/true));
  params.initially_hidden = true;
  std::unique_ptr<content::WebContents> contents = content::WebContents::Create(params);
  Document::CreateForWebContents(contents.get(), std::move(page));
  return contents;
}

bool Is(content::WebContents* contents) {
  return Of(contents) != nullptr;
}

bool Is(content::RenderFrameHost* frame) {
  return frame && frame->GetStoragePartition()->GetConfig().partition_domain() == kStorage;
}

void Load(content::WebContents* contents, const std::string& url) {
  Document* document = Of(contents);
  document->url_ = url;
  document->loading_ = true;
  contents->GetController().LoadURLWithParams(
      content::NavigationController::LoadURLParams(GURL(kPage)));
}

std::string ShownURL(content::WebContents* contents) {
  return Of(contents)->url_;
}

void Send(content::WebContents* contents, const char* data, size_t length, bool binary) {
  Document* document = Of(contents);
  if (!document || !document->proxy_) {
    return;
  }
  const std::string_view message(data, length);
  if (binary) {
    document->proxy_->PostWebMessage(blink::WebMessageArrayBufferPayload::CreateFromBigBuffer(
        mojo_base::BigBuffer(base::as_byte_span(message)), std::nullopt));
  } else {
    document->proxy_->PostWebMessage(base::UTF8ToUTF16(message));
  }
}

void Pressed(content::WebContents* contents) {
  if (Document* document = Of(contents)) {
    ++document->presses_;
  }
}

void AddThrottle(content::NavigationThrottleRegistry& registry) {
  if (Is(registry.GetNavigationHandle().GetWebContents())) {
    registry.AddThrottle(std::make_unique<Throttle>(registry));
  }
}

mojo::PendingRemote<network::mojom::URLLoaderFactory> LoaderFactory(
    const std::string& scheme,
    content::FrameTreeNodeId frame) {
  Document* document =
      scheme == kScheme ? Of(content::WebContents::FromFrameTreeNodeId(frame)) : nullptr;
  if (!document) {
    return {};
  }
  mojo::PendingRemote<network::mojom::URLLoaderFactory> remote;
  base::MakeSelfDeleting<Loader>(document->page_, remote.InitWithNewPipeAndPassReceiver());
  return remote;
}

}  // namespace documents
}  // namespace project_b
