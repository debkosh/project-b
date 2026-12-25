// A phone's part of downloads (docs/daily-driver.md): no Save panel, so the file goes where
// Go said; once done it is copied into the phone's shared Downloads, where the Files app and
// other apps find it, and opened from there.

#include <memory>
#include <utility>

#include "base/android/jni_android.h"
#include "base/android/jni_string.h"
#include "base/functional/callback.h"
#include "base/time/default_clock.h"
#include "base/logging.h"
#include "components/download/network/android/network_status_listener_android.h"
#include "components/download/network/network_status_listener.h"
#include "net/base/network_change_notifier.h"
#include "components/download/public/common/android/auto_resumption_handler.h"
#include "components/download/public/task/empty_task_scheduler.h"
#include "components/download/public/task/task_manager_impl.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/android/jni_headers/Downloads_jni.h"
#include "project_b/engine/android/jni_headers/Networks_jni.h"
#include "project_b/engine/browser/downloads.h"
#include "project_b/engine/browser/hooks.h"

namespace project_b {

using base::android::AttachCurrentThread;
using base::android::ConvertJavaStringToUTF8;
using base::android::ConvertUTF8ToJavaString;

void ChooseSavePath(content::WebContents* contents,
                    const base::FilePath& suggested,
                    base::OnceCallback<void(const base::FilePath&)> chosen) {
  std::move(chosen).Run(suggested);
}

namespace {

// Tells the resumer of the phone's networks what Networks.java is told. Chromium's own listener
// asks Android as one goes, and Android 10 can name one already gone (docs/fragility.md).
// TRIAL: Chromium's own two listeners, the downloads' and the pages', beside ours, in the log.
class Beside : public download::NetworkStatusListener::Observer,
               public net::NetworkChangeNotifier::ConnectionTypeObserver {
 public:
  Beside() {
    theirs_.Start(this);
    net::NetworkChangeNotifier::AddConnectionTypeObserver(this);
  }
  void OnNetworkStatusReady(net::NetworkChangeNotifier::ConnectionType type) override {
    Say("chromium's ready", type);
  }
  void OnNetworkChanged(net::NetworkChangeNotifier::ConnectionType type) override {
    Say("chromium's told", type);
  }
  void OnConnectionTypeChanged(net::NetworkChangeNotifier::ConnectionType type) override {
    Say("the page's told", type);
  }
  static void Say(const char* who, net::NetworkChangeNotifier::ConnectionType type) {
    LOG(WARNING) << "download trial: " << who << " "
                 << net::NetworkChangeNotifier::ConnectionTypeToString(type);
  }

 private:
  download::NetworkStatusListenerAndroid theirs_;
};

class NetworkListener;
NetworkListener* g_network_listener = nullptr;

class NetworkListener : public download::NetworkStatusListener {
 public:
  NetworkListener() = default;
  ~NetworkListener() override { Stop(); }

  void Start(download::NetworkStatusListener::Observer* observer) override {
    observer_ = observer;
    g_network_listener = this;
    static Beside* beside = new Beside();
    (void)beside;
    Beside::Say("ours ready", GetConnectionType());
  }
  void Stop() override {
    observer_ = nullptr;
    if (g_network_listener == this) {
      g_network_listener = nullptr;
    }
  }
  net::NetworkChangeNotifier::ConnectionType GetConnectionType() override {
    return static_cast<net::NetworkChangeNotifier::ConnectionType>(
        Java_Networks_type(AttachCurrentThread()));
  }
  void Changed(net::NetworkChangeNotifier::ConnectionType type) {
    Beside::Say("ours told", type);
    if (Downloads* downloads = Downloads::Get()) {
      downloads->NetworkChanged(type);
    }
    if (observer_) {
      observer_->OnNetworkChanged(type);
    }
  }
};

}  // namespace

static void JNI_Networks_Changed(JNIEnv* env, int32_t type) {
  if (g_network_listener) {
    g_network_listener->Changed(static_cast<net::NetworkChangeNotifier::ConnectionType>(type));
  }
}

// As Chrome's DownloadManagerService makes it, but for the listener above and the scheduler:
// Chrome's own has Android start Chrome again to resume. Our engine knows no download of an
// earlier run (Go keeps the list, and Retry starts one over), so there would be nothing to
// resume, and none is scheduled.
void MakeAutoResume() {
  if (download::AutoResumptionHandler::Get()) {
    return;
  }
  auto config = std::make_unique<download::AutoResumptionHandler::Config>();
  config->auto_resumption_size_limit = kAutoResumeLimit;
  download::AutoResumptionHandler::Create(
      std::make_unique<NetworkListener>(),
      std::make_unique<download::TaskManagerImpl>(std::make_unique<download::EmptyTaskScheduler>()),
      std::move(config), base::DefaultClock::GetInstance());
  // It resumes nothing until told the downloads of earlier runs: there are none.
  download::AutoResumptionHandler::Get()->SetResumableDownloads({});
}

void PublishFile(const base::FilePath& path, const std::string& mime_type) {
  JNIEnv* env = AttachCurrentThread();
  Java_Downloads_publish(env, ConvertUTF8ToJavaString(env, path.AsUTF8Unsafe()),
                         ConvertUTF8ToJavaString(env, mime_type));
}

bool DeleteDownload(const base::FilePath& path) {
  JNIEnv* env = AttachCurrentThread();
  return Java_Downloads_delete(env, ConvertUTF8ToJavaString(env, path.AsUTF8Unsafe()));
}

void ShowDownload(int64_t id,
                  const std::string& name,
                  const base::FilePath& path,
                  int32_t state,
                  int64_t received,
                  int64_t total,
                  bool paused) {
  JNIEnv* env = AttachCurrentThread();
  Java_Downloads_show(env, id, ConvertUTF8ToJavaString(env, name),
                      ConvertUTF8ToJavaString(env, path.AsUTF8Unsafe()), state, received, total,
                      paused);
}

// A finished file's copy in the shared Downloads, by its path, to Go, which keeps the copy's
// address as the download's path from then on.
static void JNI_Downloads_Published(JNIEnv* env,
                                    const jni_zero::JavaRef<jstring>& jpath,
                                    const jni_zero::JavaRef<jstring>& jaddress) {
  hooks::Args args;
  args.Str(ConvertJavaStringToUTF8(env, jpath));
  args.Str(ConvertJavaStringToUTF8(env, jaddress));
  hooks::Fire(PB_EVENT_DOWNLOAD_PUBLISHED, args);
}

// A notification's Pause, Resume or Cancel, by Go's id for the download, to Go as the
// bar's and the Downloads page's buttons go.
static void JNI_Downloads_Command(JNIEnv* env, int64_t id, int32_t command) {
  hooks::Args args;
  args.Int(id);
  args.Int(command);
  hooks::Fire(PB_EVENT_DOWNLOAD_ACTION, args);
}

}  // namespace project_b

DEFINE_JNI(Downloads)
DEFINE_JNI(Networks)
