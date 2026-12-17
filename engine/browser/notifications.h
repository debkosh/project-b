#ifndef PROJECT_B_ENGINE_BROWSER_NOTIFICATIONS_H_
#define PROJECT_B_ENGINE_BROWSER_NOTIFICATIONS_H_

#include <cstdint>
#include <map>
#include <string>
#include <utility>
#include <vector>

#include "base/memory/raw_ptr.h"
#include "base/memory/weak_ptr.h"
#include "base/time/time.h"
#include "content/public/browser/platform_notification_service.h"
#include "content/public/browser/storage_partition_config.h"
#include "url/gurl.h"

namespace content {
class BrowserContext;
class StoragePartition;
}

namespace project_b {

// The notifications a profile's pages show (docs/daily-driver.md): content's side of them.
// Each one goes to Go first, which says whether it shows and puts it on the system itself
// (core/system); a click on it there reaches Go, which fires the page's click event through
// Click. One the page closes, Go hears of, to take it off the system.
class Notifications : public content::PlatformNotificationService {
 public:
  explicit Notifications(content::BrowserContext* context);
  Notifications(const Notifications&) = delete;
  Notifications& operator=(const Notifications&) = delete;
  ~Notifications() override;

  // A click on a notification a site showed, by its id: fires the page's click event, or its
  // service worker's, in this run's or an earlier one's. partitions are every workspace's. One
  // closed or gone is ignored.
  void Click(const std::string& id, const std::vector<content::StoragePartition*>& partitions);

  // How many of a site's were shown in this run. A push's is among them by the time its worker
  // has ended (Push).
  int ShownBy(const GURL& origin) const;

  void DisplayNotification(
      const std::string& notification_id,
      const GURL& origin,
      const GURL& document_url,
      const blink::PlatformNotificationData& notification_data,
      const blink::NotificationResources& notification_resources) override;
  void DisplayPersistentNotification(
      const std::string& notification_id,
      const GURL& service_worker_origin,
      const GURL& origin,
      const blink::PlatformNotificationData& notification_data,
      const blink::NotificationResources& notification_resources) override;
  void CloseNotification(const std::string& notification_id) override;
  void ClosePersistentNotification(const std::string& notification_id) override;
  void GetDisplayedNotifications(
      DisplayedNotificationsCallback callback) override;
  void GetDisplayedNotificationsForOrigin(
      const GURL& origin,
      DisplayedNotificationsCallback callback) override;
  void ScheduleTrigger(base::Time timestamp) override;
  base::Time ReadNextTriggerTimestamp() override;
  int64_t ReadNextPersistentNotificationId() override;
  void RecordNotificationUkmEvent(
      const content::NotificationDatabaseData& data) override;

 private:
  // Asks Go, which shows it on the system, then fires the page's show event.
  void Show(const std::string& id,
            const GURL& origin,
            const GURL& page,
            const blink::PlatformNotificationData& data,
            bool persistent);

  // When a workspace's storage last had a notification, null for never.
  using Kept = std::pair<base::Time, content::StoragePartitionConfig>;

  // Fires a service worker's click event in the workspace that showed it last.
  void ClickNewest(const std::string& id, const GURL& site, std::vector<Kept> kept);

  raw_ptr<content::BrowserContext> context_;
  // This run's, each by its id, with its site.
  std::map<std::string, GURL> shown_;
  std::map<GURL, int> shown_by_;
  int64_t next_persistent_id_;
  base::WeakPtrFactory<Notifications> weak_factory_{this};
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_NOTIFICATIONS_H_
