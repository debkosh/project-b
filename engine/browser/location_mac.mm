#include "project_b/engine/browser/content_browser_client.h"
#include "services/device/public/cpp/geolocation/geolocation_system_permission_manager.h"
#include "services/device/public/cpp/geolocation/system_geolocation_source_apple.h"

namespace project_b {

// One for the app's life, as Chromium's own says: macOS may take the permission back from a
// location manager made later (crbug.com/40155239). Content asks for it as its device service
// starts. Making it asks the person nothing.
device::GeolocationSystemPermissionManager*
ContentBrowserClient::GetGeolocationSystemPermissionManager() {
  using Manager = device::GeolocationSystemPermissionManager;
  if (!Manager::GetInstance()) {
    Manager::SetInstance(device::SystemGeolocationSourceApple::
                             CreateGeolocationSystemPermissionManager());
  }
  return Manager::GetInstance();
}

}  // namespace project_b
