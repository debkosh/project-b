#include "project_b/engine/browser/content_browser_client.h"

#include "base/check.h"
#include "base/functional/bind.h"
#include "base/files/file_path.h"
#include "base/path_service.h"
#include "build/build_config.h"
#include "components/embedder_support/user_agent_utils.h"
#include "components/version_info/version_info_with_user_agent.h"
#include "components/spellcheck/spellcheck_buildflags.h"
#include "content/public/browser/browser_context.h"
#include "content/public/browser/navigation_controller.h"
#include "content/public/browser/navigation_handle.h"
#include "content/public/browser/navigation_throttle_registry.h"
#include "content/public/browser/page_navigator.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/service_worker_version_base_info.h"
#include "content/public/browser/site_instance.h"
#include "content/public/browser/certificate_request_result_type.h"
#include "content/public/browser/client_certificate_delegate.h"
#include "content/public/browser/generated_code_cache_settings.h"
#include "net/ssl/client_cert_identity.h"
#include "net/ssl/ssl_cert_request_info.h"
#include "net/ssl/ssl_info.h"
#include "net/ssl/ssl_private_key.h"
#include "net/cert/x509_certificate.h"
#include "content/public/browser/overlay_window.h"
#include "content/public/browser/web_contents.h"
#include "content/public/common/content_descriptors.h"
#include "mojo/public/cpp/bindings/binder_map.h"
#include "net/base/net_errors.h"
#include "net/http/http_request_headers.h"
#include "services/network/public/cpp/resource_request.h"
#include "services/network/public/mojom/websocket.mojom.h"
#include "third_party/blink/public/common/loader/url_loader_throttle.h"
#if BUILDFLAG(IS_LINUX) || BUILDFLAG(IS_ANDROID)
#include "components/crash/core/app/crashpad.h"
#include "content/public/browser/posix_file_descriptor_info.h"
#endif
#if BUILDFLAG(IS_LINUX)
#include "base/strings/string_number_conversions.h"
#include "components/crash/core/app/crash_switches.h"
#endif
#if BUILDFLAG(IS_ANDROID)
#include "components/crash/content/browser/crash_handler_host_linux.h"
#endif
#include "project_b/engine/browser/badges.h"
#include "project_b/engine/browser/blocker.h"
#include "project_b/engine/browser/certificates.h"
#include "project_b/engine/browser/desktop_site.h"
#include "project_b/engine/browser/documents.h"
#include "project_b/engine/browser/forms.h"
#include "project_b/engine/browser/permissions.h"
#include "project_b/engine/browser/printing.h"
#include "project_b/engine/browser/proxy_configs.h"
#include "project_b/engine/browser/secure_dns.h"
#include "project_b/engine/browser/site_features.h"
#include "project_b/engine/browser/video_window.h"
#include "project_b/engine/common/block_rules.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/https_first.h"
#include "project_b/engine/browser/page_tab.h"
#include "project_b/engine/browser/browser_main_parts.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/events.h"
#include "services/network/public/mojom/network_context.mojom.h"
#include "third_party/blink/public/mojom/badging/badging.mojom.h"
#include "third_party/blink/public/mojom/webshare/webshare.mojom.h"
#include "third_party/blink/public/mojom/persistent_renderer_prefs.mojom.h"
#include "third_party/blink/public/common/web_preferences/web_preferences.h"
#include "ui/native_theme/native_theme.h"

#if BUILDFLAG(IS_ANDROID)
#include "base/android/content_uri_utils.h"
#include "base/posix/global_descriptors.h"
#include "content/public/browser/posix_file_descriptor_info.h"
#include "project_b/engine/android/descriptors.h"
#include "services/service_manager/public/cpp/interface_provider.h"
#else
#include "base/no_destructor.h"
#include "project_b/engine/browser/devtools.h"
#include "project_b/engine/browser/passkeys.h"
#endif
#include "content/public/browser/login_delegate.h"
#include "content/public/common/url_constants.h"
#include "net/base/auth.h"
#include "net/http/http_response_headers.h"
#include "project_b/engine/browser/dialogs.h"
#include "project_b/engine/browser/storage_scope.h"

#if BUILDFLAG(IS_MAC)
#include "base/apple/bundle_locations.h"
#include "base/apple/foundation_util.h"
#endif

#if !BUILDFLAG(IS_ANDROID)
#include "components/performance_manager/embedder/binders.h"
#include "components/performance_manager/embedder/performance_manager_registry.h"
#endif

#if BUILDFLAG(USE_BROWSER_SPELLCHECKER)
#include "project_b/engine/browser/spelling.h"
#endif

namespace project_b {

ContentBrowserClient::ContentBrowserClient() = default;
ContentBrowserClient::~ContentBrowserClient() = default;

std::unique_ptr<content::BrowserMainParts>
ContentBrowserClient::CreateBrowserMainParts(bool is_integration_test) {
  return std::make_unique<BrowserMainParts>();
}

namespace {

#if BUILDFLAG(IS_LINUX) || BUILDFLAG(IS_ANDROID)
// A child's crash reaches the browser's crashpad handler through this socket, which every
// child gets, as content_shell hands it on (docs/crash-and-error-reports.md).
void ShareCrashSignal(content::PosixFileDescriptorInfo* mappings) {
#if BUILDFLAG(IS_ANDROID)
  const int fd = crashpad::CrashHandlerHost::Get()->GetDeathSignalSocket();
#else
  int fd = -1;
  pid_t pid;
  if (!crash_reporter::GetHandlerSocket(&fd, &pid)) {
    fd = -1;
  }
#endif
  if (fd >= 0) {
    mappings->Share(kCrashDumpSignal, fd);
  }
}
#endif

}  // namespace

#if BUILDFLAG(IS_ANDROID) || BUILDFLAG(IS_LINUX)
// A renderer can't open the APK, so the pak goes along as an open file; and every child
// gets the crash handler's socket.
void ContentBrowserClient::GetAdditionalMappedFilesForChildProcess(
    const base::CommandLine& command_line,
    int child_process_id,
    content::PosixFileDescriptorInfo* mappings) {
#if BUILDFLAG(IS_ANDROID)
  auto* descriptors = base::GlobalDescriptors::GetInstance();
  mappings->ShareWithRegion(kPakDescriptor, descriptors->Get(kPakDescriptor),
                            descriptors->GetRegion(kPakDescriptor));
#endif
  ShareCrashSignal(mappings);
}
#endif
#if BUILDFLAG(IS_ANDROID)

// A content:// address opens in a tab, as Open does for a download in the phone's Downloads,
// except one of the app's own providers that it doesn't export, which no other app could
// read either. Chrome's rule. Since Chromium 158, content refuses every content:// address
// unless the embedder says yes, and the tab showed ERR_BLOCKED_BY_CLIENT.
bool ContentBrowserClient::IsContentSchemeURLNavigationAllowed(const GURL& url) {
  if (!url.is_valid() || url.host().empty()) {
    return false;
  }
  return base::ResolveContentUriOwner(base::FilePath(url.spec())) !=
         base::ContentUriOwner::kNonExportedFromCurrentApp;
}
#else
// Every child process runs the helper, which has no Go in it.
// The helper beside the main binary in a build, and in an app of its own in the packed app:
// one whose Info.plist says LSUIElement, so no child process ever shows in the Dock, as a
// capture service that touches the camera would otherwise.
base::FilePath ContentBrowserClient::GetChildProcessPath(
    int flags,
    content::ChildProcessId child_process_id) {
#if BUILDFLAG(IS_LINUX)
  // Linux has one binary: a child is this one with --type, and never loads Go (app/main_linux.cc).
  base::FilePath exe;
  CHECK(base::PathService::Get(base::FILE_EXE, &exe));
  return exe;
#else
#if BUILDFLAG(IS_MAC)
  if (base::apple::AmIBundled()) {
    return base::apple::OuterBundlePath()
        .Append(FILE_PATH_LITERAL("Contents/Frameworks/Project B Helper.app"))
        .Append(FILE_PATH_LITERAL("Contents/MacOS/project_b_helper"));
  }
#endif
  base::FilePath dir;
  CHECK(base::PathService::Get(base::DIR_EXE, &dir));
  return dir.Append(FILE_PATH_LITERAL("project_b_helper"));
#endif
}

std::unique_ptr<content::DevToolsManagerDelegate>
ContentBrowserClient::CreateDevToolsManagerDelegate() {
  return std::make_unique<DevToolsManagerDelegate>();
}

void ContentBrowserClient::GetAdditionalWebUISchemes(
    std::vector<std::string>* additional_schemes) {
  additional_schemes->push_back(content::kChromeDevToolsScheme);
}
#endif

void ContentBrowserClient::AppendExtraCommandLineSwitches(
    base::CommandLine* command_line,
    int child_process_id) {
  block_rules::AppendTo(command_line);
#if BUILDFLAG(IS_LINUX)
  // A child sets the crash handler as the one process that may ptrace it, as Yama's
  // ptrace_scope 1 asks, so the handler can read it when it crashes; it learns the
  // handler's pid from this switch, as content_shell hands it on.
  int fd;
  pid_t pid;
  if (crash_reporter::GetHandlerSocket(&fd, &pid)) {
    command_line->AppendSwitchASCII(crash_reporter::switches::kCrashpadHandlerPid,
                                    base::NumberToString(pid));
  }
#endif
}

void ContentBrowserClient::ExposeInterfacesToRenderer(
    service_manager::BinderRegistry* registry,
    blink::AssociatedInterfaceRegistry* associated_registry,
    content::RenderProcessHost* render_process_host) {
  site_features::ExposeTo(associated_registry, render_process_host);
  blocker::ExposeTo(registry);
#if !BUILDFLAG(IS_ANDROID)
  auto* performance = performance_manager::PerformanceManagerRegistry::GetInstance();
  performance->CreateProcessNode(render_process_host);
  performance->GetBinders().ExposeInterfacesToRendererProcess(registry, render_process_host);
#endif
}

#if !BUILDFLAG(IS_ANDROID)
void ContentBrowserClient::OnWebContentsCreated(content::WebContents* web_contents) {
  performance_manager::PerformanceManagerRegistry::GetInstance()
      ->MaybeCreatePageNodeForWebContents(web_contents);
  ContentBrowserClientHooks::OnWebContentsCreated(web_contents);
}

void ContentBrowserClient::ExposeInterfacesToChild(
    mojo::BinderMapWithContext<content::BrowserChildProcessHost*>* map) {
  performance_manager::PerformanceManagerRegistry::GetInstance()
      ->GetBinders()
      .ExposeInterfacesToBrowserChildProcess(map);
}
#endif

void ContentBrowserClient::RegisterAssociatedInterfaceBindersForRenderFrameHost(
    content::RenderFrameHost& render_frame_host,
    blink::AssociatedInterfaceRegistry& associated_registry) {
  ContentBrowserClientHooks::RegisterAssociatedInterfaceBindersForRenderFrameHost(
      render_frame_host, associated_registry);
  printing::BindFrame(render_frame_host, associated_registry);
}

void ContentBrowserClient::WillCreateURLLoaderFactory(
    content::BrowserContext* browser_context,
    content::RenderFrameHost* frame,
    int render_process_id,
    URLLoaderFactoryType type,
    const url::Origin& request_initiator,
    const net::IsolationInfo& isolation_info,
    std::optional<int64_t> navigation_id,
    ukm::SourceIdObj ukm_source_id,
    network::URLLoaderFactoryBuilder& factory_builder,
    mojo::PendingRemote<network::mojom::TrustedURLLoaderHeaderClient>*
        header_client,
    bool* bypass_redirect_checks,
    bool* disable_secure_dns,
    network::mojom::URLLoaderFactoryOverridePtr* factory_override,
    scoped_refptr<base::SequencedTaskRunner> navigation_response_task_runner,
    bool is_for_network_service) {
  blocker::WillCreateURLLoaderFactory(type, navigation_id, factory_builder);
}

bool ContentBrowserClient::IsClipboardPasteAllowed(
    content::RenderFrameHost* frame) {
  return content::WebContents::FromRenderFrameHost(frame)
             ->HasRecentInteraction() ||
         Permissions::JustAllowedClipboard(frame);
}

void ContentBrowserClient::RenderProcessWillLaunch(
    content::RenderProcessHost* host) {
  blocker::RendererLaunching(host);
  forms::RendererLaunching(host);
  ContentBrowserClientHooks::RenderProcessWillLaunch(host);
}

bool ContentBrowserClient::WillInterceptWebSocket(
    content::RenderFrameHost* frame,
    content::BrowserContext* browser_context) {
  return block_rules::Any();
}

// One to a blocked host is dropped, which the page sees as a failed connection; any
// other opens as content would have opened it.
void ContentBrowserClient::CreateWebSocket(
    content::RenderFrameHost* frame,
    WebSocketFactory factory,
    const GURL& url,
    const net::SiteForCookies& site_for_cookies,
    const std::optional<std::string>& user_agent,
    mojo::PendingRemote<network::mojom::WebSocketHandshakeClient>
        handshake_client,
    WebSocketOptions options) {
  if (block_rules::Blocks(url)) {
    return;
  }
  std::vector<network::mojom::HttpHeaderPtr> headers;
  if (user_agent) {
    headers.push_back(network::mojom::HttpHeader::New(
        net::HttpRequestHeaders::kUserAgent, *user_agent));
  }
  std::move(factory).Run(url, std::move(headers), std::move(handshake_client),
                         mojo::NullRemote(), std::move(options.header_client));
}

// Every navigation gets the gate, which asks Go about a tab's top-level ones, the
// generated throttle, whose hooks cross to Go only when something subscribed to them, and
// the blocker's, which asks what a frame's page hides and runs as its response arrives.
std::vector<std::unique_ptr<blink::URLLoaderThrottle>>
ContentBrowserClient::CreateURLLoaderThrottles(
    const network::ResourceRequest& request,
    content::BrowserContext* browser_context,
    const base::RepeatingCallback<content::WebContents*()>& wc_getter,
    content::NavigationUIData* navigation_ui_data,
    content::FrameTreeNodeId frame_tree_node_id,
    std::optional<int64_t> navigation_id) {
  std::vector<std::unique_ptr<blink::URLLoaderThrottle>> throttles;
  if (navigation_id) {
    if (auto easing = site_features::EasePoliciesFor(request, wc_getter)) {
      throttles.push_back(std::move(easing));
    }
  }
  return throttles;
}

bool ContentBrowserClient::HandleExternalProtocol(
    const GURL& url,
    base::RepeatingCallback<content::WebContents*()> web_contents_getter,
    content::FrameTreeNodeId frame_tree_node_id,
    content::NavigationUIData* navigation_data,
    bool is_primary_main_frame,
    bool is_in_fenced_frame_tree,
    network::mojom::WebSandboxFlags sandbox_flags,
    ui::PageTransition page_transition,
    bool has_user_gesture,
    const std::optional<url::Origin>& initiating_origin,
    content::RenderFrameHost* initiator_document,
    const net::IsolationInfo& isolation_info,
    mojo::PendingRemote<network::mojom::URLLoaderFactory>* out_factory) {
  content::WebContents* contents = web_contents_getter.Run();
  if (is_primary_main_frame && !is_in_fenced_frame_tree &&
      (has_user_gesture || events::ChainOpensApps(contents))) {
    events::OutsideLink(contents, url);
  }
  return true;
}

// Made as any tab the engine makes on its own, so Go hears of it before its first navigation
// and shows it. A worker of another context than the profile's opens none.
void ContentBrowserClient::OpenURL(
    content::SiteInstance* site_instance,
    const content::OpenURLParams& params,
    base::OnceCallback<void(content::WebContents*)> callback) {
  Engine* engine = Engine::Get();
  if (!engine || site_instance->GetBrowserContext() != engine->browser_context()) {
    std::move(callback).Run(nullptr);
    return;
  }
  PageTab* tab = engine->CreateTab(engine->WorkspaceOf(site_instance));
  Engine::TabOpened(/*opener=*/0, tab->id(), params.url, /*foreground=*/true,
                    /*new_window=*/false, /*tapped=*/true);
  content::NavigationController::LoadURLParams load(params);
  load.override_user_agent = desktop_site::OptionFor(tab->contents(), params.url);
  tab->contents()->GetController().LoadURLWithParams(load);
  std::move(callback).Run(tab->contents());
}

void ContentBrowserClient::CreateThrottlesForNavigation(
    content::NavigationThrottleRegistry& registry) {
  documents::AddThrottle(registry);
  registry.AddThrottle(std::make_unique<events::Gate>(registry));
  registry.AddThrottle(std::make_unique<NavigationThrottleHooks>(registry));
  blocker::AddThrottle(registry);
}

void ContentBrowserClient::CreateThrottlesForCommitWithoutUrlLoader(
    content::NavigationThrottleRegistry& registry) {
  documents::AddThrottle(registry);
}

mojo::PendingRemote<network::mojom::URLLoaderFactory>
ContentBrowserClient::CreateNonNetworkNavigationURLLoaderFactory(
    const std::string& scheme,
    content::FrameTreeNodeId frame_tree_node_id) {
  return documents::LoaderFactory(scheme, frame_tree_node_id);
}

std::vector<std::unique_ptr<content::URLLoaderRequestInterceptor>>
ContentBrowserClient::WillCreateURLLoaderRequestInterceptors(
    content::NavigationUIData* navigation_ui_data,
    content::FrameTreeNodeId frame_tree_node_id,
    int64_t navigation_id,
    bool force_no_https_upgrade,
    scoped_refptr<base::SequencedTaskRunner> navigation_response_task_runner) {
  std::vector<std::unique_ptr<content::URLLoaderRequestInterceptor>> interceptors;
  interceptors.push_back(
      std::make_unique<https_first::Interceptor>(frame_tree_node_id, navigation_id));
  return interceptors;
}

// Content's certificate errors as Go names them; the rest are "invalid".
void ContentBrowserClient::AllowCertificateError(
    content::WebContents* web_contents,
    int cert_error,
    const net::SSLInfo& ssl_info,
    const GURL& request_url,
    bool is_primary_main_frame_request,
    bool strict_enforcement,
    base::OnceCallback<void(content::CertificateRequestResultType)> callback) {
  const int64_t tab = web_contents ? hooks::TabOf(web_contents) : 0;
  // A revoked certificate, one known interception software made, and a site that demands
  // a valid one can't be passed.
  const bool passable = !strict_enforcement && cert_error != net::ERR_CERT_REVOKED &&
                        cert_error != net::ERR_CERT_KNOWN_INTERCEPTION_BLOCKED;
  // Why, by Chromium's classification; a date error's clock is judged on this device
  // (certificates.cc), so Go is asked at once.
  std::string other_host;
  const std::string reason =
      CertificateErrorReason(cert_error, ssl_info, request_url, &other_host);
  const net::X509Certificate* chain =
      ssl_info.cert ? ssl_info.cert.get() : ssl_info.unverified_cert.get();
  hooks::Args args;
  args.Int(tab);
  args.Str(request_url.spec());
  args.Str(reason);
  args.Bool(is_primary_main_frame_request);
  args.Bool(passable);
  args.Str(other_host);
  args.Str(is_primary_main_frame_request ? CertificateChainJSON(chain) : "");
  PBValue allow;
  const bool go = hooks::Ask(PB_EVENT_CERTIFICATE_ERROR, args, &allow) && allow.i;
  std::move(callback).Run(go ? content::CERTIFICATE_REQUEST_RESULT_TYPE_CONTINUE
                             : content::CERTIFICATE_REQUEST_RESULT_TYPE_DENY);
}

// What Chrome reports, "Chrome/<CHROMIUM_VERSION>": DevTools' /json/version and
// Browser.getVersion show it, and ChromeDriver reads the browser's version from it. The
// user agent pages see comes from GetUserAgent, not from this.
std::unique_ptr<content::LoginDelegate> ContentBrowserClient::CreateLoginDelegate(
    const net::AuthChallengeInfo& auth_info,
    content::WebContents* web_contents,
    content::BrowserContext* browser_context,
    const content::GlobalRequestID& request_id,
    bool is_request_for_primary_main_frame_navigation,
    bool is_request_for_navigation,
    const GURL& url,
    scoped_refptr<net::HttpResponseHeaders> response_headers,
    bool first_auth_attempt,
    bool do_not_prompt_for_login,
    content::GuestPageHolder* guest_page_holder,
    content::LoginDelegate::LoginAuthRequiredCallback auth_required_callback) {
  // A request that may not ask the person is cancelled, as content does with no delegate.
  if (do_not_prompt_for_login) {
    return nullptr;
  }
  return Dialogs::Get()->SignIn(web_contents, auth_info, std::move(auth_required_callback));
}

#if !BUILDFLAG(IS_ANDROID)
content::WebAuthenticationDelegate*
ContentBrowserClient::GetWebAuthenticationDelegate() {
  static base::NoDestructor<PasskeyPolicy> policy;
  return policy.get();
}

std::unique_ptr<content::AuthenticatorRequestClientDelegate>
ContentBrowserClient::GetWebAuthenticationRequestDelegate(
    content::RenderFrameHost* render_frame_host) {
  return std::make_unique<PasskeyRequest>(render_frame_host);
}
#endif

#if BUILDFLAG(IS_MAC) || BUILDFLAG(IS_ANDROID)
std::unique_ptr<content::VideoOverlayWindow>
ContentBrowserClient::CreateWindowForVideoPictureInPicture(
    content::VideoPictureInPictureWindowController* controller) {
  return CreateVideoWindow(controller);
}
#endif

std::string ContentBrowserClient::GetProduct() {
  return std::string(version_info::GetProductNameAndVersionForUserAgent());
}

std::string ContentBrowserClient::GetUserAgent() {
  return embedder_support::GetUserAgent();
}

// The client hints a page reads, navigator.userAgentData and the Sec-CH-UA headers: Chrome's,
// with its brands, platform and version. Without this, content's default is empty, and sites
// that check them, Google's sign-in among them, took the app for an unsafe browser.
blink::UserAgentMetadata ContentBrowserClient::GetUserAgentMetadata() {
  return embedder_support::GetUserAgentMetadata();
}

base::OnceClosure ContentBrowserClient::SelectClientCertificate(
    content::BrowserContext* browser_context,
    content::ChildProcessId process_id,
    content::WebContents* web_contents,
    net::SSLCertRequestInfo* cert_request_info,
    net::ClientCertIdentityList client_certs,
    std::unique_ptr<content::ClientCertificateDelegate> delegate) {
  delegate->ContinueWithCertificate(nullptr, nullptr);
  return base::OnceClosure();
}

// A network service just made, or made again after it crashed, hears Secure DNS again, as
// Chrome's SystemNetworkContextManager tells it (docs/secure-dns.md).
void ContentBrowserClient::OnNetworkServiceCreated(
    network::mojom::NetworkService* network_service) {
  ContentBrowserClientHooks::OnNetworkServiceCreated(network_service);
  secure_dns::Apply(network_service);
}

// A link whose address ends in #pb-download, or #pb-download=<a title for it>, is saved as
// a download, from the page it is on, whatever its type and wherever it is: the video
// downloader's Download. The title is only a name Go may give the file when its own says
// nothing (docs/daily-driver.md, "Naming downloads"). Chromium ignores
// `download` on another site's link and opens the file in a tab, where a site that serves its
// files only to its own pages refuses it (docs/site-features.md). The fragment never reaches
// the server, and the file takes its server's name.
bool ContentBrowserClient::ShouldForceDownloadResource(content::BrowserContext* browser_context,
                                                       const GURL& url,
                                                       const std::string& mime_type) {
  return url.has_ref() && (url.ref() == "pb-download" || url.ref().starts_with("pb-download="));
}

// Cookies and the HTTP cache are saved in the partition's folder, as Chrome lays a
// profile out: chromium/Network/Cookies and chromium/Cache. Cookies are stored as
// Chromium writes them, unencrypted, with no OS keychain. Session cookies are not kept
// across a quit, Chromium's default. An in-memory partition gets no files. Every
// partition goes through the command line's proxy or the system's (ProxyConfigs). DevTools
// lays its own proxy over these params after this.
void ContentBrowserClient::ConfigureNetworkContextParams(
    content::BrowserContext* context,
    bool in_memory,
    const base::FilePath& relative_partition_path,
    network::mojom::NetworkContextParams* network_context_params,
    cert_verifier::mojom::CertVerifierCreationParams*
        cert_verifier_creation_params) {
  ContentBrowserClientHooks::ConfigureNetworkContextParams(
      context, in_memory, relative_partition_path, network_context_params,
      cert_verifier_creation_params);
  network_context_params->enable_encrypted_cookies = false;
  // As Chrome sets it.
  network_context_params->split_auth_cache_by_network_anonymization_key = true;
  ProxyConfigs::Get()->AddTo(network_context_params);
  if (in_memory) {
    return;
  }
  base::FilePath path = context->GetPath().Append(relative_partition_path);
  auto& file_paths = network_context_params->file_paths;
  file_paths = network::mojom::NetworkContextFilePaths::New();
  file_paths->data_directory = path.Append(FILE_PATH_LITERAL("Network"));
  file_paths->cookie_database_name =
      base::FilePath(FILE_PATH_LITERAL("Cookies"));
  file_paths->http_server_properties_file_name =
      base::FilePath(FILE_PATH_LITERAL("Network Persistent State"));
  file_paths->transport_security_persister_file_name =
      base::FilePath(FILE_PATH_LITERAL("TransportSecurity"));
  file_paths->http_cache_directory = path.Append(FILE_PATH_LITERAL("Cache"));
}

// The sandboxed network process may only write under these folders. It starts before a
// copy that picks its profile has one, so it may write under the copy's folder, which
// holds every profile it can run on.
std::vector<base::FilePath>
ContentBrowserClient::GetNetworkContextsParentDirectory() {
  return {CopyDir()};
}

// A site's scripts are kept compiled, so a later visit doesn't compile them again: in the
// partition's folder, chromium/Code Cache for the profile's own. Content keeps none for our own
// pages, whose storage is in memory, and erases them with the HTTP cache. 0 leaves the size to
// Chromium, which goes by the free space on the disk.
content::GeneratedCodeCacheSettings
ContentBrowserClient::GetGeneratedCodeCacheSettings(content::BrowserContext* context) {
  return content::GeneratedCodeCacheSettings(true, 0, context->GetPath());
}

content::StoragePartitionConfig ContentBrowserClient::GetStoragePartitionConfigForSite(
    content::BrowserContext* browser_context,
    const GURL& site) {
  if (const content::StoragePartitionConfig* scoped = StorageScope::Current()) {
    return *scoped;
  }
  return ContentBrowserClientHooks::GetStoragePartitionConfigForSite(browser_context, site);
}

// A binder that takes the receiver and drops it: the call goes nowhere, and the page that
// made it keeps its renderer, where an interface with no binder at all gets it killed.
template <typename Context, typename Interface>
void DropReceiver(Context, mojo::PendingReceiver<Interface>) {}

void ContentBrowserClient::RegisterBrowserInterfaceBindersForFrame(
    content::RenderFrameHost* render_frame_host,
    mojo::BinderMapWithContext<content::RenderFrameHost*>* map) {
#if !BUILDFLAG(IS_ANDROID)
  performance_manager::PerformanceManagerRegistry::GetInstance()
      ->GetBinders()
      .ExposeInterfacesToRenderFrame(map);
#endif
  // navigator.setAppBadge, which chat and mail pages call. It has no feature to turn off.
  map->Add<blink::mojom::BadgeService>(&badges::BindForFrame);
#if BUILDFLAG(IS_ANDROID)
  // navigator.share: WebShare.java's.
  map->Add<blink::mojom::ShareService>(
      [](content::RenderFrameHost* frame,
         mojo::PendingReceiver<blink::mojom::ShareService> receiver) {
        frame->GetJavaInterfaces()->GetInterface(std::move(receiver));
      });
#endif
#if BUILDFLAG(USE_BROWSER_SPELLCHECKER)
  map->Add<spellcheck::mojom::SpellCheckHost>(&spelling::Bind);
#endif
  // The line wrap box on a view-source: page.
  map->Add<blink::mojom::PersistentRendererPrefsService>(
      &DropReceiver<content::RenderFrameHost*,
                    blink::mojom::PersistentRendererPrefsService>);
}

void ContentBrowserClient::RegisterBrowserInterfaceBindersForServiceWorker(
    content::BrowserContext* browser_context,
    const content::ServiceWorkerVersionBaseInfo& service_worker_version_info,
    mojo::BinderMapWithContext<const content::ServiceWorkerVersionBaseInfo&>* map) {
  // navigator.setAppBadge from a push handler.
  map->Add<blink::mojom::BadgeService>(&badges::BindForServiceWorker);
}

namespace {

// The colour scheme pages prefer: the app's theme when it is light or dark, and as the
// system is otherwise, which the web's native theme follows: on the Mac its appearance,
// on Android the phone's dark mode (BrowserWindow.applyTheme).
blink::mojom::PreferredColorScheme PagesColorScheme() {
  int theme = Engine::Get() ? Engine::Get()->theme() : 0;
  bool dark = theme == 2 ||
              (theme == 0 && ui::NativeTheme::GetInstanceForWeb()->preferred_color_scheme() ==
                                 ui::NativeTheme::PreferredColorScheme::kDark);
  return dark ? blink::mojom::PreferredColorScheme::kDark
              : blink::mojom::PreferredColorScheme::kLight;
}

}  // namespace

void ContentBrowserClient::OverrideWebPreferences(
    content::WebContents* web_contents,
    content::SiteInstance& main_frame_site,
    blink::web_pref::WebPreferences* prefs) {
  prefs->preferred_color_scheme = PagesColorScheme();
  prefs->preferred_root_scrollbar_color_scheme = prefs->preferred_color_scheme;
#if BUILDFLAG(IS_ANDROID)
  // Android's font size, as Chrome passes it (chrome_content_browser_client.cc's
  // kWebKitFontScaleFactor): a page with <meta name="text-scale" content="scale"> grows
  // its text by it, ours among them, and the furthest zoom grows with it.
  prefs->font_scale_factor = Engine::font_scale();
  if (desktop_site::IsStore(web_contents->GetVisibleURL())) {
    prefs->viewport_meta_enabled = true;
  }
#endif
}

bool ContentBrowserClient::WebPreferencesNeedUpdateForColorRelatedStateChanges(
    content::WebContents& web_contents,
    const content::SiteInstance& main_frame_site) const {
  return web_contents.GetOrCreateWebPreferences().preferred_color_scheme !=
         PagesColorScheme();
}

}  // namespace project_b
