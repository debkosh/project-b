#include "project_b/engine/browser/desktop_site.h"

#include <set>
#include <utility>

#include "base/no_destructor.h"
#include "build/build_config.h"
#include "content/public/browser/navigation_entry.h"
#include "content/public/browser/web_contents.h"
#include "net/base/registry_controlled_domains/registry_controlled_domain.h"
#include "project_b/engine/common/extensions_on.h"
#include "url/gurl.h"
#include "url/url_constants.h"

#if BUILDFLAG(IS_ANDROID)
#include "base/android/device_info.h"
#include "base/feature_list.h"
#include "components/embedder_support/user_agent_utils.h"
#include "third_party/blink/public/common/features.h"
#include "third_party/blink/public/common/user_agent/user_agent_metadata.h"
#endif

namespace project_b {
namespace desktop_site {

namespace {

using Option = content::NavigationController::UserAgentOverrideOption;

struct Sites {
  bool by_default = false;
  std::set<std::string> domains;
};

Sites& sites() {
  static base::NoDestructor<Sites> s;
  return *s;
}

#if BUILDFLAG(IS_ANDROID)
// The site's choice for url: by its registrable domain, or its host where it has none, as
// Go keeps it (core/sites SiteOf).
bool For(const GURL& url) {
  if (IsStore(url)) {
    return true;
  }
  if (!url.SchemeIsHTTPOrHTTPS()) {
    return sites().by_default;
  }
  std::string domain = net::registry_controlled_domains::GetDomainAndRegistry(
      url, net::registry_controlled_domains::INCLUDE_PRIVATE_REGISTRIES);
  if (domain.empty()) {
    domain = url.host();
  }
  return sites().domains.contains(domain) != sites().by_default;
}

// Chrome on Android's desktop user agent and client hints, as
// JNI_ContentUtils_SetUserAgentOverride makes them (chrome/browser/android/content/
// content_utils.cc): desktop Linux's string, the phone's own metadata with mobile ?0.
blink::UserAgentOverride DesktopUserAgent() {
  constexpr char kLinuxInfoStr[] = "X11; Linux x86_64";
  constexpr char kChromeOSInfoStr[] = "X11; CrOS x86_64 14541.0.0";

  bool spoof_as_chromeos =
      base::FeatureList::IsEnabled(blink::features::kAndroidDesktopUASpoofAsChromeOS);
  bool android_desktop_ua_platform =
      base::FeatureList::IsEnabled(blink::features::kAndroidDesktopUAPlatform);

  const blink::UserAgentMetadata metadata = embedder_support::GetUserAgentMetadata();

  blink::UserAgentOverride spoofed_ua;
  spoofed_ua.ua_string_override = embedder_support::BuildUserAgentFromOSAndProduct(
      spoof_as_chromeos ? kChromeOSInfoStr : kLinuxInfoStr,
      embedder_support::GetProductAndVersion());
  spoofed_ua.ua_metadata_override = metadata;
  spoofed_ua.ua_metadata_override->platform =
      android_desktop_ua_platform ? "Android" : (spoof_as_chromeos ? "Chrome OS" : "Linux");
  if (!android_desktop_ua_platform) {
    spoofed_ua.ua_metadata_override->platform_version = std::string();
  }
  if (!base::FeatureList::IsEnabled(blink::features::kAndroidDesktopUAModel) ||
      !base::android::device_info::is_desktop()) {
    spoofed_ua.ua_metadata_override->model = std::string();
  }
  spoofed_ua.ua_metadata_override->mobile = false;
  spoofed_ua.ua_metadata_override->form_factors =
      embedder_support::GetFormFactorsClientHint(metadata, /*is_mobile=*/false);
  spoofed_ua.ua_metadata_override->architecture =
      embedder_support::GetAndroidDesktopCpuArchitecture();
  spoofed_ua.ua_metadata_override->bitness = "64";
  spoofed_ua.ua_metadata_override->wow64 = false;
  return spoofed_ua;
}
#endif

}  // namespace

bool IsStore(const GURL& url) {
#if BUILDFLAG(IS_ANDROID)
  return ExtensionsOn() && url.SchemeIs(url::kHttpsScheme) &&
         url.host() == "chromewebstore.google.com";
#else
  return false;
#endif
}

void SetSites(bool by_default, std::vector<std::string> domains) {
  sites().by_default = by_default;
  sites().domains = std::set<std::string>(std::make_move_iterator(domains.begin()),
                                          std::make_move_iterator(domains.end()));
}

void Follow(content::WebContents* contents) {
#if BUILDFLAG(IS_ANDROID)
  contents->SetUserAgentOverride(DesktopUserAgent(),
                                 /*override_in_new_tabs=*/sites().by_default);
#endif
}

bool Shown(content::WebContents* contents) {
#if BUILDFLAG(IS_ANDROID)
  content::NavigationEntry* entry = contents->GetController().GetLastCommittedEntry();
  return entry && entry->GetIsOverridingUserAgent();
#else
  return false;
#endif
}

Option OptionFor(content::WebContents* contents, const GURL& url) {
#if BUILDFLAG(IS_ANDROID)
  bool want = For(url.is_empty() || !url.is_valid() ? contents->GetVisibleURL() : url);
  if (want != Shown(contents)) {
    return want ? Option::UA_OVERRIDE_TRUE : Option::UA_OVERRIDE_FALSE;
  }
#endif
  return Option::UA_OVERRIDE_INHERIT;
}

bool Switch(content::WebContents* contents, bool on) {
#if BUILDFLAG(IS_ANDROID)
  if (Shown(contents) == on) {
    return false;
  }
  content::NavigationController& controller = contents->GetController();
  content::NavigationEntry* entry = controller.GetLastCommittedEntry();
  // As Chrome's, nothing on the initial entry: a reload there may commit an unrelated
  // pending entry as the initial one (crbug.com/40063008).
  if (!entry || entry->IsInitialEntry()) {
    return false;
  }
  entry->SetIsOverridingUserAgent(on);
  // Content's own UpdateOverridingUserAgent, which a public caller reaches this way: the
  // renderer's preferences again, so its viewport follows.
  contents->OnWebPreferencesChanged();
  controller.LoadOriginalRequestURL();
  return true;
#else
  return false;
#endif
}

bool SwitchIfNeeded(content::WebContents* contents) {
  if (OptionFor(contents, GURL()) == Option::UA_OVERRIDE_INHERIT) {
    return false;
  }
  return Switch(contents, !Shown(contents));
}

}  // namespace desktop_site
}  // namespace project_b
