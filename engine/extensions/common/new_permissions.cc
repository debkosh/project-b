#include "project_b/engine/extensions/common/new_permissions.h"

#include <algorithm>
#include <string_view>

#include "base/containers/fixed_flat_set.h"
#include "base/strings/strcat.h"
#include "base/strings/string_util.h"
#include "extensions/common/permissions/api_permission.h"
#include "extensions/common/permissions/permission_set.h"
#include "extensions/common/url_pattern.h"
#include "extensions/common/url_pattern_set.h"

namespace project_b {

namespace {

// The permissions an update may add without asking: Chrome has no warning for these
// (chrome_permission_message_rules.cc). Any other asks, one that is new to us too. The same
// list as quiet in core/extensions/words.go, which a test there holds it to.
constexpr auto kQuiet = base::MakeFixedFlatSet<std::string_view>({
    "activeTab",
    "alarms",
    "background",
    "contextMenus",
    "cookies",
    "declarativeContent",
    "declarativeNetRequestWithHostAccess",
    "devtools",
    "dns",
    "fontSettings",
    "gcm",
    "identity",
    "idle",
    "offscreen",
    "power",
    "publicSuffix",
    "runtime",
    "scripting",
    "search",
    "sidePanel",
    "storage",
    "system.cpu",
    "system.display",
    "system.memory",
    "tts",
    "unlimitedStorage",
    "userScripts",
    "webRequest",
    "webRequestAuthProvider",
    "webRequestBlocking",
});

bool IsEverySite(const URLPattern& pattern) {
  return pattern.match_all_urls() ||
         (pattern.match_subdomains() && pattern.host().empty());
}

// Whether a pattern reaches every host another does. Path and scheme don't count, as in
// Chrome.
bool CoversHosts(const URLPattern& wide, const URLPattern& narrow) {
  if (IsEverySite(wide)) {
    return true;
  }
  if (IsEverySite(narrow) ||
      (narrow.match_subdomains() && !wide.match_subdomains())) {
    return false;
  }
  return narrow.host() == wide.host() ||
         (wide.match_subdomains() &&
          base::EndsWith(narrow.host(), base::StrCat({".", wide.host()})));
}

}  // namespace

std::vector<std::string> NewPermissions(
    const extensions::PermissionSet& granted,
    const extensions::PermissionSet& requested) {
  std::vector<std::string> added;
  for (const extensions::APIPermission* permission : requested.apis()) {
    if (!granted.apis().count(permission->id()) &&
        !kQuiet.contains(permission->name())) {
      added.push_back(permission->name());
    }
  }
  for (const URLPattern& site : requested.effective_hosts()) {
    if (std::ranges::none_of(granted.effective_hosts(),
                             [&site](const URLPattern& had) {
                               return CoversHosts(had, site);
                             })) {
      added.push_back(site.GetAsString());
    }
  }
  return added;
}

}  // namespace project_b
