#ifndef PROJECT_B_ENGINE_EXTENSIONS_COMMON_NEW_PERMISSIONS_H_
#define PROJECT_B_ENGINE_EXTENSIONS_COMMON_NEW_PERMISSIONS_H_

#include <string>
#include <vector>

namespace extensions {
class PermissionSet;
}

namespace project_b {

// What requested asks for beyond granted that the user is to agree to, as the manifest
// names it: permissions, then sites. Those Chrome gives without a warning are left out, and
// so is a site granted already, by a wider pattern or for another path or scheme.
std::vector<std::string> NewPermissions(
    const extensions::PermissionSet& granted,
    const extensions::PermissionSet& requested);

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_EXTENSIONS_COMMON_NEW_PERMISSIONS_H_
