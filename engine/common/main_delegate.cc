#include "project_b/engine/common/main_delegate.h"

#include <string>

#include "base/base_switches.h"
#include "base/check.h"
#include "base/command_line.h"
#include "base/files/file_path.h"
#include "base/logging.h"
#include "base/logging/logging_settings.h"
#include "base/path_service.h"
#include "build/build_config.h"
#include "components/crash/core/common/crash_key.h"
#include "content/public/common/content_features.h"
#include "content/public/common/content_switches.h"
#include "net/base/features.h"
#include "net/http/http_network_session.h"
#include "net/socket/client_socket_pool_manager.h"
#include "project_b/engine/buildflags/buildflags.h"
#include "project_b/engine/common/content_client.h"
#include "project_b/engine/common/crash_reporter.h"
#include "project_b/engine/common/extensions_on.h"
#include "project_b/engine/common/renderer_client.h"
#include "project_b/engine/common/utility_client.h"
#include "third_party/blink/public/common/features_generated.h"
#include "third_party/blink/public/common/switches.h"
#include "ui/base/resource/resource_bundle.h"

#if BUILDFLAG(PB_EXTENSIONS)
#include "content/public/utility/content_utility_client.h"
#include "project_b/engine/extensions/common/extensions_client.h"
#include "project_b/engine/extensions/renderer/content_renderer_client.h"
#include "project_b/engine/extensions/utility/content_utility_client.h"
#endif

#if BUILDFLAG(IS_MAC)
#include "base/apple/bundle_locations.h"
#include "base/apple/foundation_util.h"
#endif

#if BUILDFLAG(IS_ANDROID)
#include "base/android/apk_assets.h"
#include "base/files/file.h"
#include "base/posix/global_descriptors.h"
#include "content/public/browser/android/compositor.h"
#include "content/public/browser/browser_main_runner.h"
#include "project_b/engine/android/descriptors.h"
#endif

namespace project_b {

namespace {

// Appends features to the list switch already holds, if any.
void AppendToList(base::CommandLine* command_line,
                  const char* list_switch,
                  const char* features) {
  std::string list = features;
  std::string given = command_line->GetSwitchValueASCII(list_switch);
  if (!given.empty()) {
    list = given + "," + list;
  }
  command_line->AppendSwitchASCII(list_switch, list);
}

// Web APIs whose browser side is Chrome's, not content's, and that are on by default: a
// page that uses one asks for an interface no one binds, and content kills its renderer
// for it, as DuckDuckGo's search did with getInstalledRelatedApps on Android. Turned off,
// they are simply not there, and a page that checks for them carries on without. The
// lists are the rows of core/webfeatures/registry.json that are off (docs/web-features.md);
// one with no feature to turn off gets an empty binder instead
// (ContentBrowserClient::RegisterBrowserInterfaceBindersForFrame).
//
// The browser process turns them off; content passes both switches to every renderer.
void DisableChromeOnlyBlinkFeatures() {
  base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  if (command_line->HasSwitch(switches::kProcessType)) {
    return;
  }
  AppendToList(command_line, switches::kDisableBlinkFeatures,
               BUILDFLAG(PB_DISABLE_BLINK_FEATURES));
  AppendToList(command_line, switches::kDisableFeatures,
               BUILDFLAG(PB_DISABLE_FEATURES));
}

// Network features Chrome sets in its own start-up, and content leaves to the app. The third is for
// the scripts kept compiled (ContentBrowserClient::GetGeneratedCodeCacheSettings).
void NetworkAsInChrome() {
  base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  if (command_line->HasSwitch(switches::kProcessType)) {
    return;
  }
  AppendToList(command_line, switches::kEnableFeatures,
               net::features::kSplitCacheByNetworkIsolationKey.name);
  AppendToList(command_line, switches::kEnableFeatures,
               net::features::kPartitionConnectionsByNetworkIsolationKey.name);
  AppendToList(command_line, switches::kEnableFeatures,
               net::features::kSplitCodeCacheByNetworkIsolationKey.name);
}

#if BUILDFLAG(IS_MAC) || BUILDFLAG(IS_ANDROID)
// The media session may float a page's video itself, on a page with no handler for it, when Go
// says its tab was left (docs/popout-video.md). Blink has it as an experiment, off, as the rest
// of it is Chrome's, which ours stands in for.
void LetVideosFloat() {
  base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  if (command_line->HasSwitch(switches::kProcessType)) {
    return;
  }
  AppendToList(command_line, switches::kEnableFeatures,
               blink::features::kBrowserInitiatedAutomaticPictureInPicture.name);
}
#endif

#if BUILDFLAG(IS_MAC)
// A page's position comes from macOS alone (docs/location.md). By default Chromium asks a lookup
// of its own at Google when Wi-Fi is off. tools/location_lookup.py holds this line.
void LocationFromTheSystem() {
  base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  if (!command_line->HasSwitch(switches::kProcessType)) {
    AppendToList(command_line, switches::kEnableFeatures,
                 "LocationProviderManager:LocationProviderManagerMode/PlatformOnly");
  }
}
#endif

#if !BUILDFLAG(IS_ANDROID)
// A tab can give its page's memory back and stay a tab (docs/sleeping-tabs.md). Content has
// it on for Android; Chrome turns it on for the desktop, as this does.
void AllowDiscard() {
  base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  if (!command_line->HasSwitch(switches::kProcessType)) {
    AppendToList(command_line, switches::kEnableFeatures, features::kWebContentsDiscard.name);
  }
}

// Pages say when something is typed in them or a call begins, which keeps a tab awake
// (docs/sleeping-tabs.md). Blink says it only with this on, which Chrome's renderer client does;
// without it the browser hears nothing, and a half-filled form would sleep. Content passes the
// switch to every renderer.
void HearWhatIsTyped() {
  base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  if (!command_line->HasSwitch(switches::kProcessType)) {
    AppendToList(command_line, switches::kEnableBlinkFeatures, "PerformanceManagerInstrumentation");
  }
}
#endif

#if BUILDFLAG(IS_ANDROID)
// A phone's pages raster on the GPU without multisampling. With content's default of four
// samples, a page with SVG paths inside a rounded box left tiles of its own undrawn, stale
// or magenta, on the emulators' GPUs both emulated and the host's, while the same page in
// Chrome on them drew right; with none, it draws right and still rasters on the GPU.
void RasterWithoutMultisampling() {
  base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  if (command_line->HasSwitch(switches::kProcessType) ||
      command_line->HasSwitch(blink::switches::kGpuRasterizationMSAASampleCount)) {
    return;
  }
  command_line->AppendSwitchASCII(blink::switches::kGpuRasterizationMSAASampleCount, "0");
}

// A site that is allowed gets the position Android gives the app, approximate or precise as the
// person answered Android (docs/location.md). With this on, a site would have a level of its own:
// a grant without one ends the app on a CHECK, and approximate fails once the app has precise.
// tools/location_lookup.py holds this line.
void PositionAsAndroidGivesIt() {
  base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  if (!command_line->HasSwitch(switches::kProcessType)) {
    AppendToList(command_line, switches::kDisableFeatures, "ApproximateGeolocationPermission");
  }
}

// A name a control takes from another element, a label around it or aria-labelledby, goes
// to Android's text, as it did in Chrome until Chromium put it in Android 16's supplemental
// description instead. TalkBack 16 doesn't speak a control's supplemental description, so
// it said "On, Switch" with no name (docs/fragility.md, "Switches named by other words
// heard with no name").
void NamesFromOtherElementsAsText() {
  base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  if (command_line->HasSwitch(switches::kProcessType)) {
    return;
  }
  AppendToList(command_line, switches::kDisableFeatures,
               features::kAccessibilityPopulateSupplementalDescriptionApi.name);
}
#endif

// Twelve connections to a site on HTTP/1.1, where Chromium opens six (docs/daily-driver.md,
// "Queued"): Go runs at most six downloads from a site, so its pages keep six of their own.
// With six in all, six big downloads from a site held every connection to it: a seventh, a
// Retry and the site's own pages waited unseen until one ended. In every process, as the
// network service runs in the browser's on some phones and in a helper elsewhere; the limit
// is Chromium's own global, set only by this function, which its tests use.
void TwelveConnectionsPerSite() {
  net::ClientSocketPoolManager::set_max_sockets_per_group_for_test(
      net::HttpNetworkSession::SocketPoolType::kNormal, 12);
}

}  // namespace

MainDelegate::MainDelegate() = default;
MainDelegate::~MainDelegate() = default;

content::ContentClient* MainDelegate::CreateContentClient() {
  content_client_ = std::make_unique<ContentClient>();
  return content_client_.get();
}

std::optional<int> MainDelegate::BasicStartupComplete() {
  DisableChromeOnlyBlinkFeatures();
  NetworkAsInChrome();
#if BUILDFLAG(IS_MAC) || BUILDFLAG(IS_ANDROID)
  LetVideosFloat();
#endif
#if BUILDFLAG(IS_MAC)
  LocationFromTheSystem();
#endif
#if !BUILDFLAG(IS_ANDROID)
  AllowDiscard();
  HearWhatIsTyped();
#endif
  TwelveConnectionsPerSite();
#if BUILDFLAG(IS_ANDROID)
  RasterWithoutMultisampling();
  NamesFromOtherElementsAsText();
  PositionAsAndroidGivesIt();
#endif
#if BUILDFLAG(IS_MAC)
  // Inside an app, content looks for its files under the "framework bundle". We have
  // no framework, so that's the app's Contents folder: the helper's own app sits in
  // Contents/Frameworks, and finds the app's three folders up from its own.
  if (base::apple::AmIBundled()) {
    base::FilePath bundle = base::apple::MainBundlePath();
    base::FilePath contents = bundle.DirName().BaseName().value() == "Frameworks"
                                  ? bundle.DirName().DirName()
                                  : bundle.Append(FILE_PATH_LITERAL("Contents"));
    base::apple::SetOverrideFrameworkBundlePath(contents);
  }
#endif
#if BUILDFLAG(IS_ANDROID)
  content::Compositor::Initialize();
#endif

  logging::LoggingSettings settings;
  settings.logging_dest =
      logging::LOG_TO_SYSTEM_DEBUG_LOG | logging::LOG_TO_STDERR;
  CHECK(logging::InitLogging(settings));
  return std::nullopt;
}

void MainDelegate::PreSandboxStartup() {
  // Crashpad first, as content_shell does, so a crash from here on leaves a dump. A zygote's
  // children start theirs as they are forked.
  const std::string process_type =
      base::CommandLine::ForCurrentProcess()->GetSwitchValueASCII(switches::kProcessType);
#if BUILDFLAG(IS_LINUX)
  if (process_type != switches::kZygoteProcess) {
    StartCrashReporter(process_type);
  }
#else
  StartCrashReporter(process_type);
#endif
  crash_reporter::InitializeCrashKeys();

#if BUILDFLAG(PB_EXTENSIONS)
  // Here, not earlier: the client holds the store's URLs, and a URL can't be made
  // before content has named its schemes.
  if (ExtensionsOn()) {
    extensions_client_ = std::make_unique<ExtensionsClient>();
    extensions::ExtensionsClient::Set(extensions_client_.get());
  }
#endif
#if BUILDFLAG(IS_ANDROID)
  // A renderer has a different user and can't open the APK, so it was handed an open file.
  auto* descriptors = base::GlobalDescriptors::GetInstance();
  int pak_fd = descriptors->MaybeGet(kPakDescriptor);
  base::MemoryMappedFile::Region region;
  if (pak_fd >= 0) {
    region = descriptors->GetRegion(kPakDescriptor);
  } else {
    pak_fd = base::android::OpenApkAsset("assets/project_b.pak", &region);
    CHECK_GE(pak_fd, 0);
    descriptors->Set(kPakDescriptor, pak_fd, region);
  }
  base::File pak_file(pak_fd);
  ui::ResourceBundle::InitSharedInstanceWithPakFileRegion(pak_file.Duplicate(),
                                                          region);
  ui::ResourceBundle::GetSharedInstance().AddDataPackFromFileRegion(
      std::move(pak_file), region, ui::k100Percent);
#else
  base::FilePath pak;
  CHECK(base::PathService::Get(base::DIR_ASSETS, &pak));
  ui::ResourceBundle::InitSharedInstanceWithPakPath(
      pak.Append(FILE_PATH_LITERAL("project_b.pak")));
#endif
}

#if BUILDFLAG(IS_LINUX)
void MainDelegate::ZygoteForked() {
  StartCrashReporter(
      base::CommandLine::ForCurrentProcess()->GetSwitchValueASCII(switches::kProcessType));
}
#endif

content::ContentRendererClient* MainDelegate::CreateContentRendererClient() {
#if BUILDFLAG(PB_EXTENSIONS)
  if (ExtensionsOn()) {
    renderer_client_ = std::make_unique<ContentRendererClient>();
    return renderer_client_.get();
  }
#endif
  renderer_client_ = std::make_unique<RendererClient>();
  return renderer_client_.get();
}

content::ContentUtilityClient* MainDelegate::CreateContentUtilityClient() {
#if BUILDFLAG(PB_EXTENSIONS)
  if (ExtensionsOn()) {
    utility_client_ = std::make_unique<ContentUtilityClient>();
    return utility_client_.get();
  }
#endif
  utility_client_ = std::make_unique<UtilityClient>();
  return utility_client_.get();
}

#if BUILDFLAG(IS_ANDROID)
// Android's looper is the message loop, so this only starts the browser and returns. Content never
// shuts down on Android, so the runner is left alive on purpose.
std::variant<int, content::MainFunctionParams> MainDelegate::RunProcess(
    const std::string& process_type,
    content::MainFunctionParams main_function_params) {
  if (!process_type.empty()) {
    return std::move(main_function_params);
  }
  std::unique_ptr<content::BrowserMainRunner> runner =
      content::BrowserMainRunner::Create();
  int code = runner->Initialize(std::move(main_function_params));
  CHECK_LT(code, 0);
  std::ignore = runner.release();
  return 0;
}
#endif

}  // namespace project_b
