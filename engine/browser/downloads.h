#ifndef PROJECT_B_ENGINE_BROWSER_DOWNLOADS_H_
#define PROJECT_B_ENGINE_BROWSER_DOWNLOADS_H_

#include <cstdint>
#include <map>
#include <optional>
#include <string>

#include "base/files/file_path.h"
#include "base/functional/callback.h"
#include "base/memory/raw_ptr.h"
#include "base/memory/weak_ptr.h"
#include "base/time/time.h"
#include "base/timer/timer.h"
#include "build/build_config.h"
#include "components/download/public/common/download_item.h"
#include "content/public/common/referrer.h"
#include "net/base/network_change_notifier.h"
#include "content/public/browser/download_manager.h"
#include "content/public/browser/download_manager_delegate.h"
#include "content/public/browser/web_contents.h"
#include "ui/base/page_transition_types.h"
#include "url/gurl.h"
#include "url/origin.h"

namespace project_b {

// A profile's downloads (docs/daily-driver.md). Go says where each goes, or refuses it,
// and hears every change to each; the Save panel is the system's own. The engine keeps
// no list: Go does.
class Downloads : public content::DownloadManagerDelegate,
                  public content::DownloadManager::Observer,
                  public download::DownloadItem::Observer {
 public:
  Downloads();
  Downloads(const Downloads&) = delete;
  Downloads& operator=(const Downloads&) = delete;
  ~Downloads() override;

  // The profile's, or null before its context has made its download manager.
  static Downloads* Get();

  void SetDownloadManager(content::DownloadManager* manager);

  // Downloads url as tab's page would, showing the Save panel first when save_as; with
  // no page, as the browser itself, as Retry does for a download that can't resume. It
  // says it comes from referrer: a site may serve its files only to its own pages.
  void DownloadURL(content::WebContents* contents,
                   const GURL& url,
                   const content::Referrer& referrer,
                   bool save_as);
  // Runs a PBDownloadCommand on download id, in its turn after the call that asks: never
  // from inside an item's news to its observers, where Go may be asking from.
  void Command(uint32_t id, int32_t command);
  // Answers a download whose target Go held (target_download): json is the answer
  // PB_EVENT_DOWNLOAD_TARGET would have given. One not held, or gone, is ignored.
  void Target(uint32_t id, const std::string& json);

#if BUILDFLAG(IS_ANDROID)
  // The phone's network is type now: resumes each download that waited for it, with its
  // tries anew. Chromium counts them over a download's whole life, so one that lost its
  // network a fifth time would fail for good.
  void NetworkChanged(net::NetworkChangeNotifier::ConnectionType type);
#endif

  // content::DownloadManagerDelegate:
  void Shutdown() override;
  bool DetermineDownloadTarget(download::DownloadItem* item,
                               download::DownloadTargetCallback* callback) override;
  void GetNextId(content::DownloadIdCallback callback) override;
  // A page's download about to start: its tab is asked, WebContentsDelegate::CanDownload,
  // as Chrome asks its tab's limiter (docs/video-streams.md).
  void CheckDownloadAllowed(
      const content::WebContents::Getter& web_contents_getter,
      const GURL& url,
      const std::string& request_method,
      std::optional<url::Origin> request_initiator,
      bool from_download_cross_origin_redirect,
      bool content_initiated,
      const std::string& mime_type,
      std::optional<ui::PageTransition> page_transition,
      content::CheckDownloadAllowedCallback check_download_allowed_cb) override;

#if BUILDFLAG(IS_MAC)
  // Chromium's service for a file that finished downloading, as Chrome gives it.
  download::QuarantineConnectionCallback GetQuarantineConnectionCallback() override;
#endif

  // content::DownloadManager::Observer:
  void OnDownloadCreated(content::DownloadManager* manager,
                         download::DownloadItem* item) override;
  void ManagerGoingDown(content::DownloadManager* manager) override;

  // download::DownloadItem::Observer:
  void OnDownloadUpdated(download::DownloadItem* item) override;
  void OnDownloadDestroyed(download::DownloadItem* item) override;

 private:
  void Run(uint32_t id, int32_t command);
  void Report(download::DownloadItem* item);
  // Goes on with a download as Go's answer says: the Save panel first, or its path, or
  // none, which cancels it.
  void Answered(download::DownloadItem* item,
                download::DownloadTargetCallback callback,
                const std::string& json);
  void Targeted(uint32_t id,
                download::DownloadTargetCallback callback,
                const base::FilePath& path);
  // Watch keeps the time each running download last received anything; CheckStalls
  // interrupts the ones silent too long.
  void Watch(download::DownloadItem* item);
  void CheckStalls();

  struct Heard {
    int64_t received;
    base::TimeTicks at;
  };
  std::map<uint32_t, Heard> heard_;
  // The downloads Go holds while it asks the person, until target_download.
  std::map<uint32_t, download::DownloadTargetCallback> held_;
  base::RepeatingTimer stall_timer_;

  raw_ptr<content::DownloadManager> manager_;
  uint32_t next_id_ = download::DownloadItem::kInvalidId + 1;
  base::WeakPtrFactory<Downloads> weak_factory_{this};
};

// What the platform does: the Save dialog over the page's window, which answers with the
// path chosen or an empty one: Chromium's own on a desktop, none on a phone.
void ChooseSavePath(content::WebContents* contents,
                    const base::FilePath& suggested,
                    base::OnceCallback<void(const base::FilePath&)> chosen);
// Hands a finished download, or a file Go kept as one, to the system where other apps find
// it, when Go asks (publish_file): on a phone, a copy in the shared Downloads, through which it is then opened. Nothing on
// a desktop, where it already is in the user's Downloads folder.
void PublishFile(const base::FilePath& path, const std::string& mime_type);
#if BUILDFLAG(IS_ANDROID)
// How much a download may have fetched for nothing and still resume by itself: Chrome's
// (DownloadUtils::GetAutoResumptionSizeLimit).
inline constexpr int kAutoResumeLimit = 10 * 1024 * 1024;
// Makes Chromium's AutoResumptionHandler, as Chrome does, once in the process: it hears the
// phone's networks and resumes by itself a download its network's end interrupted. One begun
// on Wi-Fi waits for Wi-Fi, never spending mobile data unasked; one begun on mobile data, or
// resumed on it by the person, goes on over either. Android only.
void MakeAutoResume();
// Deletes a finished download's copy in a phone's shared Downloads, by the app's path for
// it; false when there is none. Android only.
bool DeleteDownload(const base::FilePath& path);
// Shows how a download stands in the phone's notification for it (pb_abi.h show_download).
void ShowDownload(int64_t id,
                  const std::string& name,
                  const base::FilePath& path,
                  int32_t state,
                  int64_t received,
                  int64_t total,
                  bool paused);
#endif

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_DOWNLOADS_H_
