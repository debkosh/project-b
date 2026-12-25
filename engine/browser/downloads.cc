#include "project_b/engine/browser/downloads.h"

#include <memory>
#include <optional>
#include <utility>

#include "build/build_config.h"
#include "base/logging.h"
#include "base/strings/stringprintf.h"
#include "base/check.h"
#include "base/functional/bind.h"
#include "base/json/json_reader.h"
#include "base/task/sequenced_task_runner.h"
#include "base/task/thread_pool.h"
#include "base/values.h"
#include "components/download/public/common/download_interrupt_reasons.h"
#include "components/download/public/common/download_item_impl.h"
#include "components/download/public/common/download_target_info.h"
#include "components/download/public/common/download_url_parameters.h"
#include "content/public/browser/download_item_utils.h"
#include "content/public/browser/download_request_utils.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_delegate.h"
#include "content/public/common/referrer.h"
#include "services/network/public/mojom/referrer_policy.mojom.h"
#include "net/base/filename_util.h"
#include "net/traffic_annotation/network_traffic_annotation.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/hooks.h"

#if BUILDFLAG(IS_ANDROID)
#include "components/download/public/common/android/auto_resumption_handler.h"
#include "components/download/public/common/download_utils.h"
#endif

namespace project_b {

namespace {

Downloads* g_downloads = nullptr;

// A running download that receives nothing for this long has a connection that died
// without saying so, as one does across the Mac's sleep: it is interrupted as a network
// timeout, which content resumes at once on a new connection from where the file got to,
// and on Android its AutoResumptionHandler does.
// The time stops while the Mac sleeps, so it counts from the wake.
constexpr base::TimeDelta kStalled = base::Seconds(30);
constexpr base::TimeDelta kStallCheck = base::Seconds(5);

// The file name content would give the download, from its headers and address.
std::string NameOf(const GURL& url,
                   const std::string& content_disposition,
                   const std::string& suggested,
                   const std::string& mime_type) {
  return net::GenerateFileName(url, content_disposition, std::string(), suggested,
                               mime_type, "download")
      .AsUTF8Unsafe();
}

int32_t StateOf(const download::DownloadItem* item) {
  switch (item->GetState()) {
    case download::DownloadItem::COMPLETE:
      return PB_DOWNLOAD_DONE;
    case download::DownloadItem::CANCELLED:
      return PB_DOWNLOAD_CANCELLED;
    case download::DownloadItem::INTERRUPTED:
#if BUILDFLAG(IS_ANDROID)
      // One the AutoResumptionHandler will resume is waiting, as Chrome's pending one is.
      if (!item->IsPaused() && download::IsInterruptedDownloadAutoResumable(
                                   const_cast<download::DownloadItem*>(item), kAutoResumeLimit)) {
        return item->AllowMetered() ? PB_DOWNLOAD_WAITING : PB_DOWNLOAD_WAITING_WIFI;
      }
#endif
      return PB_DOWNLOAD_FAILED;
    default:
      return PB_DOWNLOAD_PROGRESS;
  }
}

#if BUILDFLAG(IS_ANDROID)
// TRIAL: what each interruption and each resuming looked like, in Android's log.
void LogState(const download::DownloadItem* item) {
  static std::map<uint32_t, std::string>* said = new std::map<uint32_t, std::string>();
  const std::string now = base::StringPrintf(
      "state=%d shown=%d reason=%s tries=%d wasted=%lld metered=%d paused=%d",
      static_cast<int>(item->GetState()), StateOf(item),
      download::DownloadInterruptReasonToString(item->GetLastReason()).c_str(),
      item->GetAutoResumeCount(), static_cast<long long>(item->GetBytesWasted()),
      item->AllowMetered(), item->IsPaused());
  std::string& last = (*said)[item->GetId()];
  if (last != now) {
    last = now;
    LOG(WARNING) << "download trial: " << item->GetId() << " " << now
                 << " received=" << item->GetReceivedBytes();
  }
}
#endif

// Why a download failed, in Go's words (engine.Download.Reason): "connection" when its
// connection failed or dropped, "server" when the server refused it, "disk" when there was
// no room for it, or "" for any other reason and for one that hasn't failed.
const char* ReasonOf(const download::DownloadItem* item) {
  if (StateOf(item) != PB_DOWNLOAD_FAILED) {
    return "";
  }
  switch (item->GetLastReason()) {
    case download::DOWNLOAD_INTERRUPT_REASON_NETWORK_FAILED:
    case download::DOWNLOAD_INTERRUPT_REASON_NETWORK_TIMEOUT:
    case download::DOWNLOAD_INTERRUPT_REASON_NETWORK_DISCONNECTED:
    case download::DOWNLOAD_INTERRUPT_REASON_NETWORK_SERVER_DOWN:
    case download::DOWNLOAD_INTERRUPT_REASON_SERVER_UNREACHABLE:
    case download::DOWNLOAD_INTERRUPT_REASON_SERVER_CONTENT_LENGTH_MISMATCH:
      return "connection";
    case download::DOWNLOAD_INTERRUPT_REASON_NETWORK_INVALID_REQUEST:
    case download::DOWNLOAD_INTERRUPT_REASON_SERVER_FAILED:
    case download::DOWNLOAD_INTERRUPT_REASON_SERVER_NO_RANGE:
    case download::DOWNLOAD_INTERRUPT_REASON_SERVER_BAD_CONTENT:
    case download::DOWNLOAD_INTERRUPT_REASON_SERVER_UNAUTHORIZED:
    case download::DOWNLOAD_INTERRUPT_REASON_SERVER_CERT_PROBLEM:
    case download::DOWNLOAD_INTERRUPT_REASON_SERVER_FORBIDDEN:
    case download::DOWNLOAD_INTERRUPT_REASON_SERVER_CROSS_ORIGIN_REDIRECT:
      return "server";
    case download::DOWNLOAD_INTERRUPT_REASON_FILE_NO_SPACE:
    case download::DOWNLOAD_INTERRUPT_REASON_FILE_TOO_LARGE:
      return "disk";
    default:
      return "";
  }
}

}  // namespace

Downloads::Downloads() {
  g_downloads = this;
}

void Downloads::SetDownloadManager(content::DownloadManager* manager) {
  manager_ = manager;
  manager_->AddObserver(this);
#if BUILDFLAG(IS_ANDROID)
  // Before any download starts: content asks it then whether the network is metered.
  MakeAutoResume();
#endif
}

// The manager outlives us: it goes with the content side of the profile's context, after
// the context's own members, this among them. So nothing of it may still point here.
Downloads::~Downloads() {
  if (manager_) {
    content::DownloadManager::DownloadVector items;
    manager_->GetAllDownloads(&items);
    for (download::DownloadItem* item : items) {
      item->RemoveObserver(this);
    }
    manager_->RemoveObserver(this);
    manager_->SetDelegate(nullptr);
  }
  if (g_downloads == this) {
    g_downloads = nullptr;
  }
}

// static
Downloads* Downloads::Get() {
  return g_downloads;
}

void Downloads::Shutdown() {
  weak_factory_.InvalidateWeakPtrs();
}

void Downloads::OnDownloadDestroyed(download::DownloadItem* item) {
  heard_.erase(item->GetId());
  held_.erase(item->GetId());
  item->RemoveObserver(this);
}

void Downloads::ManagerGoingDown(content::DownloadManager* manager) {
  manager_->RemoveObserver(this);
  manager_ = nullptr;
}

void Downloads::GetNextId(content::DownloadIdCallback callback) {
  std::move(callback).Run(next_id_++);
}

void Downloads::CheckDownloadAllowed(
    const content::WebContents::Getter& web_contents_getter,
    const GURL& url,
    const std::string& request_method,
    std::optional<url::Origin> request_initiator,
    bool from_download_cross_origin_redirect,
    bool content_initiated,
    const std::string& mime_type,
    std::optional<ui::PageTransition> page_transition,
    content::CheckDownloadAllowedCallback check_download_allowed_cb) {
  content::WebContents* contents = web_contents_getter.Run();
  // Only a download the page itself starts is asked about: one the browser starts is the
  // person's own. A download the browser begins (Download Link, Download Image, Retry)
  // comes with no transition and isn't content-initiated. A navigation that became a
  // download always says content_initiated false, and its transition doesn't tell either
  // (a script's location.href, on a phone, went with one no page can make), so its
  // initiator does: a navigation a page made has the page's origin, and one the browser
  // made (an address typed or opened, a bookmark) has none. A download another server's
  // redirect handed on was asked about when it began.
  const bool browser_started = page_transition.has_value()
                                   ? !request_initiator.has_value()
                                   : !content_initiated;
  if (browser_started || !contents || !contents->GetDelegate() ||
      from_download_cross_origin_redirect) {
    std::move(check_download_allowed_cb).Run(true);
    return;
  }
  contents->GetDelegate()->CanDownload(url, request_method,
                                       std::move(check_download_allowed_cb));
}

void Downloads::OnDownloadCreated(content::DownloadManager* manager,
                                  download::DownloadItem* item) {
  item->AddObserver(this);
#if BUILDFLAG(IS_ANDROID)
  download::AutoResumptionHandler::Get()->OnDownloadStarted(item);
#endif
}

#if BUILDFLAG(IS_ANDROID)
void Downloads::NetworkChanged(net::NetworkChangeNotifier::ConnectionType type) {
  if (!manager_ || type == net::NetworkChangeNotifier::CONNECTION_NONE ||
      type == net::NetworkChangeNotifier::CONNECTION_BLUETOOTH) {
    return;
  }
  const bool mobile = net::NetworkChangeNotifier::IsConnectionCellular(type);
  content::DownloadManager::DownloadVector items;
  manager_->GetAllDownloads(&items);
  for (download::DownloadItem* item : items) {
    // One that fetched something for nothing keeps Chromium's count of tries and of bytes, so a
    // server that can't go on from the middle isn't asked for the whole file for ever.
    if (item->GetState() == download::DownloadItem::INTERRUPTED && !item->IsPaused() &&
        (!mobile || item->AllowMetered()) && item->GetBytesWasted() == 0 &&
        download::IsInterruptedDownloadAutoResumable(item, kAutoResumeLimit)) {
      item->Resume(/*user_resume=*/true);
    }
  }
}
#endif

void Downloads::OnDownloadUpdated(download::DownloadItem* item) {
#if BUILDFLAG(IS_ANDROID)
  LogState(item);
#endif
  Watch(item);
  // Go hands a finished file to the system itself (publish_file), once it knows the file
  // is one to keep: a stream's playlist is read instead.
  if (item->IsDone()) {
    item->RemoveObserver(this);
  }
  // Nothing until Go has placed it: its path is what the list shows.
  if (!item->GetTargetFilePath().empty()) {
    Report(item);
  }
}

void Downloads::Watch(download::DownloadItem* item) {
  const uint32_t id = item->GetId();
  if (item->GetState() != download::DownloadItem::IN_PROGRESS || item->IsPaused() ||
      item->GetTargetFilePath().empty()) {
    heard_.erase(id);
  } else {
    auto it = heard_.find(id);
    if (it == heard_.end() || it->second.received != item->GetReceivedBytes()) {
      heard_[id] = {item->GetReceivedBytes(), base::TimeTicks::Now()};
    }
  }
  if (heard_.empty()) {
    stall_timer_.Stop();
  } else if (!stall_timer_.IsRunning()) {
    stall_timer_.Start(FROM_HERE, kStallCheck, this, &Downloads::CheckStalls);
  }
}

void Downloads::CheckStalls() {
  const base::TimeTicks now = base::TimeTicks::Now();
  std::vector<uint32_t> stalled;
  for (const auto& [id, heard] : heard_) {
    if (now - heard.at >= kStalled) {
      stalled.push_back(id);
    }
  }
  for (uint32_t id : stalled) {
    heard_.erase(id);
    download::DownloadItem* item = manager_ ? manager_->GetDownload(id) : nullptr;
    if (!item || item->GetState() != download::DownloadItem::IN_PROGRESS || item->IsPaused()) {
      continue;
    }
    // Content's items are all DownloadItemImpl; this is the error its file would report.
    static_cast<download::DownloadItemImpl*>(item)->DestinationError(
        download::DOWNLOAD_INTERRUPT_REASON_NETWORK_TIMEOUT, item->GetReceivedBytes(),
        std::nullopt);
  }
  if (heard_.empty()) {
    stall_timer_.Stop();
  }
}

void Downloads::Report(download::DownloadItem* item) {
  hooks::Args args;
  args.Int(item->GetId());
  args.Str(item->GetTargetFilePath().AsUTF8Unsafe());
  args.Str(item->GetURL().spec());
  args.Str(item->GetMimeType());
  args.Int(StateOf(item));
  args.Int(item->GetReceivedBytes());
  args.Int(item->GetTotalBytes());
  args.Bool(item->IsPaused());
  args.Str(ReasonOf(item));
  args.Str(item->GetReferrerUrl().spec());
  args.Str(item->GetRemoteAddress());
  hooks::Fire(PB_EVENT_DOWNLOAD_UPDATED, args);
}

bool Downloads::DetermineDownloadTarget(download::DownloadItem* item,
                                        download::DownloadTargetCallback* callback) {
  if (!item->GetForcedFilePath().empty()) {
    download::DownloadTargetInfo target;
    target.target_path = item->GetForcedFilePath();
    target.intermediate_path = item->GetForcedFilePath();
    std::move(*callback).Run(std::move(target));
    return true;
  }
  content::WebContents* contents = content::DownloadItemUtils::GetWebContents(item);
  hooks::Args args;
  args.Int(item->GetId());
  args.Int(contents ? hooks::TabOf(contents) : 0);
  args.Str(item->GetURL().spec());
  args.Str(NameOf(item->GetURL(), item->GetContentDisposition(),
                  item->GetSuggestedFilename(), item->GetMimeType()));
  args.Str(item->GetMimeType());
  args.Bool(item->GetTargetDisposition() ==
            download::DownloadItem::TARGET_DISPOSITION_PROMPT);
  // Go's answer is {"path", "prompt"}; none, or no path, refuses the download, and
  // {"hold": true} keeps it waiting, nothing saved, until Target.
  PBValue result;
  std::string json;
  if (hooks::Ask(PB_EVENT_DOWNLOAD_TARGET, args, &result)) {
    json = hooks::TakeString(result);
  }
  std::optional<base::Value> answer = base::JSONReader::Read(json, 0);
  if (answer && answer->is_dict() && answer->GetDict().FindBool("hold").value_or(false)) {
    held_[item->GetId()] = std::move(*callback);
    return true;
  }
  Answered(item, std::move(*callback), json);
  return true;
}

void Downloads::Target(uint32_t id, const std::string& json) {
  auto it = held_.find(id);
  if (it == held_.end()) {
    return;
  }
  download::DownloadTargetCallback callback = std::move(it->second);
  held_.erase(it);
  download::DownloadItem* item = manager_ ? manager_->GetDownload(id) : nullptr;
  if (!item) {
    return;
  }
  Answered(item, std::move(callback), json);
}

void Downloads::Answered(download::DownloadItem* item,
                         download::DownloadTargetCallback callback,
                         const std::string& json) {
  base::FilePath path;
  bool prompt = false;
  std::optional<base::Value> answer = base::JSONReader::Read(json, 0);
  if (answer && answer->is_dict()) {
    if (const std::string* p = answer->GetDict().FindString("path")) {
      path = base::FilePath::FromUTF8Unsafe(*p);
    }
    prompt = answer->GetDict().FindBool("prompt").value_or(false);
  }
  content::WebContents* contents = content::DownloadItemUtils::GetWebContents(item);
  auto targeted = base::BindOnce(&Downloads::Targeted, weak_factory_.GetWeakPtr(),
                                 item->GetId(), std::move(callback));
  if (prompt && !path.empty() && contents) {
    project_b::ChooseSavePath(contents, path, std::move(targeted));
  } else {
    std::move(targeted).Run(path);
  }
}

void Downloads::Targeted(uint32_t id,
                         download::DownloadTargetCallback callback,
                         const base::FilePath& path) {
  download::DownloadTargetInfo target;
  if (path.empty()) {
    // An empty target cancels it.
    target.interrupt_reason = download::DOWNLOAD_INTERRUPT_REASON_USER_CANCELED;
  } else {
    target.target_path = path;
    target.intermediate_path = path.AddExtension(FILE_PATH_LITERAL("crdownload"));
    target.target_disposition = download::DownloadItem::TARGET_DISPOSITION_OVERWRITE;
  }
  std::move(callback).Run(std::move(target));
}

void Downloads::DownloadURL(content::WebContents* contents,
                            const GURL& url,
                            const content::Referrer& referrer,
                            bool save_as) {
  if (!manager_) {
    return;
  }
  // Linux and Windows want every request to say why it is made; the Mac doesn't yet.
#if BUILDFLAG(IS_LINUX) || BUILDFLAG(IS_WIN)
  const net::NetworkTrafficAnnotationTag annotation = MISSING_TRAFFIC_ANNOTATION;
#else
  const net::NetworkTrafficAnnotationTag annotation = NO_TRAFFIC_ANNOTATION_YET;
#endif
  std::unique_ptr<download::DownloadUrlParameters> params =
      contents ? content::DownloadRequestUtils::CreateDownloadForWebContentsMainFrame(
                     contents, url, annotation)
               : std::make_unique<download::DownloadUrlParameters>(url, annotation);
  params->set_prompt(save_as);
  params->set_referrer(referrer.url);
  params->set_referrer_policy(content::Referrer::ReferrerPolicyForUrlRequest(referrer.policy));
  manager_->DownloadUrl(std::move(params));
}

// Go may ask from inside its own handling of a download's news, as it does to drop a
// playlist it has read: content is in the middle of telling the item's observers then, and
// an item may not be removed or changed meanwhile. So no command runs inside the call that
// asks for it: each is posted, and runs in its turn.
void Downloads::Command(uint32_t id, int32_t command) {
  base::SequencedTaskRunner::GetCurrentDefault()->PostTask(
      FROM_HERE, base::BindOnce(&Downloads::Run, weak_factory_.GetWeakPtr(), id, command));
}

void Downloads::Run(uint32_t id, int32_t command) {
  download::DownloadItem* item = manager_ ? manager_->GetDownload(id) : nullptr;
  if (!item) {
    return;
  }
  switch (command) {
    case PB_DOWNLOAD_CANCEL:
      item->Cancel(/*user_cancel=*/true);
      break;
    case PB_DOWNLOAD_PAUSE:
      item->Pause();
      break;
    case PB_DOWNLOAD_RESUME:
      // Retry: an interrupted download content can't pick up again starts over, as a
      // new download of its address, and this one goes.
      if (item->GetState() == download::DownloadItem::INTERRUPTED && !item->CanResume()) {
        const GURL url = item->GetURL();
        // The page it came from, again: a site may serve its files only to its own pages.
        const content::Referrer referrer(item->GetReferrerUrl(),
                                         network::mojom::ReferrerPolicy::kAlways);
        item->RemoveObserver(this);
        item->Remove();
        DownloadURL(nullptr, url, referrer, false);
        break;
      }
      item->Resume(/*user_resume=*/true);
      break;
    case PB_DOWNLOAD_REMOVE:
      item->RemoveObserver(this);
      item->Remove();
      break;
  }
}

}  // namespace project_b
