#include "project_b/engine/browser/notifications.h"

#include <algorithm>
#include <set>
#include <string_view>
#include <utility>

#include "base/barrier_callback.h"
#include "base/functional/bind.h"
#include "base/functional/callback_helpers.h"
#include "base/logging.h"
#include "base/strings/string_split.h"
#include "base/strings/utf_string_conversions.h"
#include "base/time/time.h"
#include "content/public/browser/browser_context.h"
#include "content/public/browser/notification_event_dispatcher.h"
#include "content/public/browser/platform_notification_context.h"
#include "content/public/browser/storage_partition.h"
#include "content/public/common/persistent_notification_status.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/storage_scope.h"
#include "third_party/blink/public/common/notifications/platform_notification_data.h"
#include "url/origin.h"

namespace project_b {

namespace {

// The site of a service worker's notification, which content's id for it names:
// "p#<origin>#...". A page's own starts with "n" and has none here: the page that would hear its
// click may be gone.
GURL WorkersSite(const std::string& id) {
  const std::vector<std::string_view> parts =
      base::SplitStringPiece(id, "#", base::KEEP_WHITESPACE, base::SPLIT_WANT_ALL);
  return parts.size() > 2 && parts[0] == "p" ? GURL(parts[1]) : GURL();
}

}  // namespace

// Content keeps a service worker's notifications in its database by these ids, across
// runs: starting from the time keeps a new run's clear of an earlier one's.
Notifications::Notifications(content::BrowserContext* context)
    : context_(context),
      next_persistent_id_(base::Time::Now().InMillisecondsSinceUnixEpoch()) {}

Notifications::~Notifications() = default;

void Notifications::Show(const std::string& id,
                         const GURL& origin,
                         const GURL& page,
                         const blink::PlatformNotificationData& data,
                         bool persistent) {
  std::string serialized = url::Origin::Create(origin).Serialize();
  std::string title = base::UTF16ToUTF8(data.title);
  std::string body = base::UTF16ToUTF8(data.body);
  hooks::Args args;
  args.Str(id);
  args.Str(serialized);
  args.Str(page.is_valid() ? page.spec() : std::string());
  args.Str(title);
  args.Str(body);
  PBValue show;
  if (!hooks::Ask(PB_EVENT_NOTIFICATION_SHOW, args, &show) || !show.i) {
    return;
  }
  shown_[id] = origin;
  ++shown_by_[origin];
  if (!persistent) {
    content::NotificationEventDispatcher::GetInstance()
        ->DispatchNonPersistentShowEvent(id);
  }
}

int Notifications::ShownBy(const GURL& origin) const {
  const auto it = shown_by_.find(origin);
  return it == shown_by_.end() ? 0 : it->second;
}

// A service worker's is found by its id alone: the notification may be an earlier run's, left on
// the system when the app ended. Content keeps it in the database of the workspace that showed
// it, without saying which, and a site that tags its notifications uses one id in every workspace
// it is open in. The system shows the last of them, so the newest is the one clicked.
void Notifications::Click(const std::string& id,
                          const std::vector<content::StoragePartition*>& partitions) {
  // Seen once: a tap that started the app, and no click reached the worker, with nothing logged.
  LOG(INFO) << "notifications: a click";
  shown_.erase(id);
  const GURL site = WorkersSite(id);
  if (!site.is_valid()) {
    content::NotificationEventDispatcher::GetInstance()->DispatchNonPersistentClickEvent(
        id, base::DoNothing());
    return;
  }
  const auto found = base::BarrierCallback<Kept>(
      partitions.size(),
      base::BindOnce(&Notifications::ClickNewest, weak_factory_.GetWeakPtr(), id, site));
  for (content::StoragePartition* partition : partitions) {
    partition->GetPlatformNotificationContext()->ReadNotificationDataAndRecordInteraction(
        id, site, content::PlatformNotificationContext::Interaction::NONE,
        base::BindOnce(
            [](const content::StoragePartitionConfig& in, bool has,
               const content::NotificationDatabaseData& data) {
              return Kept(has ? data.creation_time_millis : base::Time(), in);
            },
            partition->GetConfig())
            .Then(found));
  }
}

void Notifications::ClickNewest(const std::string& id,
                                const GURL& site,
                                std::vector<Kept> kept) {
  const Kept& newest = *std::ranges::max_element(kept, {}, &Kept::first);
  if (newest.first.is_null()) {
    LOG(WARNING) << "notifications: no service worker's is " << id;
    return;
  }
  StorageScope scope(newest.second);
  content::NotificationEventDispatcher::GetInstance()->DispatchNotificationClickEvent(
      context_, id, site, std::nullopt, std::nullopt,
      base::BindOnce(
          [](content::PersistentNotificationStatus status) {
            // Its worker is gone, wouldn't start, or turned the click down.
            if (status != content::PersistentNotificationStatus::kSuccess) {
              LOG(WARNING) << "notifications: a click wasn't delivered: " << static_cast<int>(status);
            }
          }));
}

void Notifications::DisplayNotification(
    const std::string& notification_id,
    const GURL& origin,
    const GURL& document_url,
    const blink::PlatformNotificationData& notification_data,
    const blink::NotificationResources& notification_resources) {
  Show(notification_id, origin, document_url, notification_data, false);
}

void Notifications::DisplayPersistentNotification(
    const std::string& notification_id,
    const GURL& service_worker_origin,
    const GURL& origin,
    const blink::PlatformNotificationData& notification_data,
    const blink::NotificationResources& notification_resources) {
  Show(notification_id, origin, GURL(), notification_data, true);
}

void Notifications::CloseNotification(const std::string& notification_id) {
  shown_.erase(notification_id);
  // One of an earlier run's may still be on the system.
  hooks::Args args;
  args.Str(notification_id);
  hooks::Fire(PB_EVENT_NOTIFICATION_CLOSED, args);
}

void Notifications::ClosePersistentNotification(
    const std::string& notification_id) {
  CloseNotification(notification_id);
}

void Notifications::GetDisplayedNotifications(
    DisplayedNotificationsCallback callback) {
  std::set<std::string> ids;
  for (const auto& [id, site] : shown_) {
    ids.insert(id);
  }
  std::move(callback).Run(std::move(ids), false);
}

void Notifications::GetDisplayedNotificationsForOrigin(
    const GURL& origin,
    DisplayedNotificationsCallback callback) {
  std::set<std::string> ids;
  for (const auto& [id, site] : shown_) {
    if (url::IsSameOriginWith(site, origin)) {
      ids.insert(id);
    }
  }
  std::move(callback).Run(std::move(ids), false);
}

void Notifications::ScheduleTrigger(base::Time timestamp) {}

base::Time Notifications::ReadNextTriggerTimestamp() {
  return base::Time::Max();
}

int64_t Notifications::ReadNextPersistentNotificationId() {
  return next_persistent_id_++;
}

void Notifications::RecordNotificationUkmEvent(
    const content::NotificationDatabaseData& data) {}

}  // namespace project_b
