#include "project_b/engine/browser/fetch.h"

#include <map>
#include <memory>
#include <optional>
#include <utility>

#include "base/functional/bind.h"
#include "base/logging.h"
#include "base/no_destructor.h"
#include "build/build_config.h"
#include "content/public/browser/storage_partition.h"
#include "net/base/isolation_info.h"
#include "net/base/net_errors.h"
#include "net/cookies/site_for_cookies.h"
#include "net/http/http_content_disposition.h"
#include "net/http/http_request_headers.h"
#include "net/http/http_response_headers.h"
#include "net/traffic_annotation/network_traffic_annotation.h"
#include "net/url_request/referrer_policy.h"
#include "net/url_request/url_request_job.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/hooks.h"
#include "services/network/public/cpp/ip_address_space_util.h"
#include "services/network/public/cpp/resource_request.h"
#include "services/network/public/cpp/shared_url_loader_factory.h"
#include "services/network/public/cpp/simple_url_loader.h"
#include "services/network/public/cpp/url_loader_completion_status.h"
#include "services/network/public/mojom/client_security_state.mojom.h"
#include "services/network/public/mojom/fetch_api.mojom.h"
#include "services/network/public/mojom/ip_address_space.mojom.h"
#include "services/network/public/mojom/url_response_head.mojom.h"
#include "url/origin.h"

namespace project_b {

namespace {

// What a fetch asks, kept while it runs, so a fetch CORS refuses can be asked again.
struct Asked {
  GURL page;
  GURL url;
  base::FilePath path;
  std::string range;
  int32_t from = PB_SPACE_ANY;
  scoped_refptr<network::SharedURLLoaderFactory> factory;
  // Asked as the page's own player asks for the parts of its video: a CORS request from
  // the page's origin, which carries that origin as its Origin, cookies only to the
  // page's own site. Media Source players fetch so, as they read the bytes; a video host
  // may refuse any other request for them. False for the person's own request, with no
  // page, and for a fetch asked again after CORS refused it.
  bool cors = false;
};

struct Fetching {
  std::unique_ptr<network::SimpleURLLoader> loader;
  Asked asked;
};

std::map<int64_t, Fetching>& Running() {
  static base::NoDestructor<std::map<int64_t, Fetching>> running;
  return *running;
}

void Start(int64_t id, Asked asked);

network::mojom::IPAddressSpace SpaceOf(int32_t from) {
  switch (from) {
    case PB_SPACE_LOOPBACK:
      return network::mojom::IPAddressSpace::kLoopback;
    case PB_SPACE_LOCAL:
      return network::mojom::IPAddressSpace::kLocal;
    default:
      return network::mojom::IPAddressSpace::kPublic;
  }
}

// An address space in Go's numbers; one content doesn't know is public, as its checks
// have it.
int32_t ToGo(network::mojom::IPAddressSpace space) {
  switch (space) {
    case network::mojom::IPAddressSpace::kLoopback:
      return PB_SPACE_LOOPBACK;
    case network::mojom::IPAddressSpace::kLocal:
      return PB_SPACE_LOCAL;
    default:
      return PB_SPACE_PUBLIC;
  }
}

void Tell(int64_t id,
          int32_t result,
          int status,
          int32_t space,
          const std::string& url,
          const std::string& mime_type,
          const std::string& name) {
  hooks::Args args;
  args.Int(id);
  args.Int(result);
  args.Int(status);
  args.Int(space);
  args.Str(url);
  args.Str(mime_type);
  args.Str(name);
  hooks::Fire(PB_EVENT_FETCHED, args);
}

// The network service's own refusals of a server more private than the asker, and of an
// address that isn't the web's, by their network errors.
bool RefusedAsLocalByNet(const network::SimpleURLLoader& loader) {
  switch (loader.NetError()) {
    case net::ERR_BLOCKED_BY_LOCAL_NETWORK_ACCESS_CHECKS:
    case net::ERR_CACHED_IP_ADDRESS_SPACE_BLOCKED_BY_LOCAL_NETWORK_ACCESS_POLICY:
    case net::ERR_INCONSISTENT_IP_ADDRESS_SPACE:
    case net::ERR_UNSAFE_REDIRECT:
    case net::ERR_UNKNOWN_URL_SCHEME:
    case net::ERR_DISALLOWED_URL_SCHEME:
      return true;
    default:
      return false;
  }
}

// Those, or a CORS error in a request that wasn't asked as CORS, as the local network
// checks give.
bool RefusedAsLocal(const network::SimpleURLLoader& loader) {
  return RefusedAsLocalByNet(loader) ||
         (loader.CompletionStatus() &&
          loader.CompletionStatus()->cors_error_status.has_value());
}

void Fetched(int64_t id, base::FilePath file) {
  auto it = Running().find(id);
  if (it == Running().end()) {
    return;
  }
  std::unique_ptr<network::SimpleURLLoader> loader = std::move(it->second.loader);
  Asked asked = std::move(it->second.asked);
  Running().erase(it);
  // A server that doesn't answer a CORS request as one, or a redirect to one, is asked
  // again as a page's plain request for another site's file, as before: what it serves to
  // any page it serves to us. The network service's refusal of a more private server is
  // not CORS's, and stands.
  if (file.empty() && asked.cors && loader->CompletionStatus() &&
      loader->CompletionStatus()->cors_error_status.has_value() &&
      !RefusedAsLocalByNet(*loader)) {
    LOG(WARNING) << "fetch " << id << " from " << asked.url.host()
                 << ": CORS refused it ("
                 << loader->CompletionStatus()->cors_error_status->cors_error
                 << "), asked again with no Origin";
    asked.cors = false;
    Start(id, std::move(asked));
    return;
  }
  const network::mojom::URLResponseHead* head = loader->ResponseInfo();
  int status = 0;
  int32_t space = PB_SPACE_PUBLIC;
  std::string mime_type, name;
  if (head) {
    if (head->headers) {
      status = head->headers->response_code();
      if (std::optional<std::string> disposition =
              head->headers->GetNormalizedHeader("content-disposition")) {
        name = net::HttpContentDisposition(*disposition, std::string()).filename();
      }
    }
    mime_type = head->mime_type;
    space = ToGo(head->remote_endpoint.address().IsValid()
                     ? network::IPEndPointToIPAddressSpace(head->remote_endpoint)
                     : head->response_address_space);
  }
  int32_t result = PB_FETCH_OK;
  if (file.empty()) {
    result = RefusedAsLocal(*loader) ? PB_FETCH_REFUSED
             : status >= 400         ? PB_FETCH_SERVER
                                     : PB_FETCH_CONNECTION;
    // The network's own word for how it failed, which only the engine knows: Go's line
    // about the same fetch (core/streams) names it by its id.
    LOG(WARNING) << "fetch " << id << " from " << loader->GetFinalURL().host()
                 << ": " << net::ErrorToShortString(loader->NetError())
                 << ", status " << status << ", asked "
                 << (asked.cors ? "as CORS, with Origin " +
                                      url::Origin::Create(asked.page).Serialize()
                                : std::string("with no Origin"));
  }
  Tell(id, result, status, space, loader->GetFinalURL().spec(), mime_type, name);
}

}  // namespace

void Fetch(int64_t id,
           content::StoragePartition* partition,
           const GURL& page,
           const GURL& url,
           const base::FilePath& path,
           const std::string& range,
           int32_t from) {
  if (!url.SchemeIsHTTPOrHTTPS() || !partition) {
    Tell(id, PB_FETCH_REFUSED, 0, PB_SPACE_PUBLIC, url.spec(), std::string(),
         std::string());
    return;
  }
  Asked asked;
  asked.page = page;
  asked.url = url;
  asked.path = path;
  asked.range = range;
  asked.from = from;
  asked.factory = partition->GetURLLoaderFactoryForBrowserProcess();
  asked.cors = page.is_valid();
  Start(id, std::move(asked));
}

namespace {

void Start(int64_t id, Asked asked) {
  auto request = std::make_unique<network::ResourceRequest>();
  request->url = asked.url;
  const GURL& page = asked.page;
  if (asked.cors) {
    // As the page's player asks: its origin as the Origin, cookies to its own site only.
    request->mode = network::mojom::RequestMode::kCors;
    request->credentials_mode = network::mojom::CredentialsMode::kSameOrigin;
  } else {
    // As a page's own request for a file of another site: no CORS is asked of the server,
    // and the cookies that go are the ones Chromium would send from that page.
    request->mode = network::mojom::RequestMode::kNoCors;
    request->credentials_mode = network::mojom::CredentialsMode::kInclude;
  }
  // The person's own request is the address's own first party.
  const url::Origin origin = url::Origin::Create(page.is_valid() ? page : asked.url);
  const net::SiteForCookies site =
      net::SiteForCookies::FromUrl(page.is_valid() ? page : asked.url);
  request->site_for_cookies = site;
  network::ResourceRequest::TrustedParams trusted;
  trusted.isolation_info = net::IsolationInfo::Create(
      net::IsolationInfo::RequestType::kOther, origin, origin, site);
  if (page.is_valid()) {
    request->request_initiator = origin;
    // The referrer the policy gives, as the page's player sends it: its origin alone to
    // another site. The network cancels a request whose referrer says more than its
    // policy allows, with ERR_BLOCKED_BY_CLIENT, before it is sent.
    request->referrer_policy =
        net::ReferrerPolicy::REDUCE_GRANULARITY_ON_TRANSITION_CROSS_ORIGIN;
    request->referrer = net::URLRequestJob::ComputeReferrerForPolicy(
        request->referrer_policy, page, asked.url);
  }
  if (asked.from != PB_SPACE_ANY) {
    auto state = network::mojom::ClientSecurityState::New();
    state->is_web_secure_context = false;
    state->ip_address_space = SpaceOf(asked.from);
    state->local_network_access_request_policy =
        network::mojom::LocalNetworkAccessRequestPolicy::kBlock;
    trusted.client_security_state = std::move(state);
  }
  request->trusted_params = std::move(trusted);
  if (!asked.range.empty()) {
    request->headers.SetHeader(net::HttpRequestHeaders::kRange,
                               "bytes=" + asked.range);
  }
  // Linux and Windows want every request to say why it is made; the Mac doesn't yet.
#if BUILDFLAG(IS_LINUX) || BUILDFLAG(IS_WIN)
  const net::NetworkTrafficAnnotationTag annotation = MISSING_TRAFFIC_ANNOTATION;
#else
  const net::NetworkTrafficAnnotationTag annotation = NO_TRAFFIC_ANNOTATION_YET;
#endif
  auto loader = network::SimpleURLLoader::Create(std::move(request), annotation);
  network::SimpleURLLoader* raw = loader.get();
  network::SharedURLLoaderFactory* factory = asked.factory.get();
  const base::FilePath path = asked.path;
  Running()[id] = Fetching{std::move(loader), std::move(asked)};
  raw->DownloadToFile(factory, base::BindOnce(&Fetched, id), path);
}

}  // namespace

void CancelFetch(int64_t id) {
  Running().erase(id);
}

}  // namespace project_b
