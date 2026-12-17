#ifndef PROJECT_B_ENGINE_BROWSER_PUSH_H_
#define PROJECT_B_ENGINE_BROWSER_PUSH_H_

#include <cstdint>
#include <memory>
#include <optional>
#include <set>
#include <string>
#include <vector>

#include "base/files/file_path.h"
#include "base/functional/callback.h"
#include "base/memory/raw_ptr.h"
#include "base/memory/scoped_refptr.h"
#include "base/memory/weak_ptr.h"
#include "base/task/sequenced_task_runner.h"
#include "build/build_config.h"
#include "components/gcm_driver/gcm_app_handler.h"
#include "components/gcm_driver/instance_id/instance_id.h"
#include "content/public/browser/push_messaging_service.h"
#include "mojo/public/cpp/bindings/pending_receiver.h"
#include "services/network/public/mojom/proxy_resolving_socket.mojom-forward.h"
#include "url/gurl.h"

namespace content {
class BrowserContext;
struct PermissionResult;
}
namespace gcm {
class GCMDriver;
}
namespace instance_id {
class InstanceIDDriver;
}
namespace os_crypt_async {
class OSCryptAsync;
}

namespace project_b {

// The pushes sites send a profile, through Google's service (docs/web-apps.md): content's side
// of PushManager, over Chromium's client of that service (components/gcm_driver). Chrome's is
// chrome/browser/push_messaging, in its browser layer. Nothing connects to Google until a site
// that may notify subscribes, or Start finds that one has. A subscription is a service worker's
// in one workspace: content names the worker by its site and number, which another workspace's
// can have too. Main thread.
class Push : public content::PushMessagingService, public gcm::GCMAppHandler {
 public:
  // dir is the profile's folder of Chromium's files.
  Push(content::BrowserContext* context, const base::FilePath& dir);
  Push(const Push&) = delete;
  Push& operator=(const Push&) = delete;
  ~Push() override;

  // Ends the subscriptions of sites that may no longer notify, and connects to the service if
  // any is left, for what those are sent from now on and were sent while the app was shut.
  void Check();

#if BUILDFLAG(IS_ANDROID)
  // Runs ready once the subscriptions are read and the client listens, for the messages Java
  // has. handled runs as each one is done with: its worker has ended, or none was run.
  void Listen(base::OnceClosure ready, base::RepeatingClosure handled);
#endif

  // content::PushMessagingService:
  void SubscribeFromDocument(const GURL& origin,
                             int64_t worker,
                             int render_process_id,
                             int render_frame_id,
                             blink::mojom::PushSubscriptionOptionsPtr options,
                             bool user_gesture,
                             RegisterCallback callback) override;
  void SubscribeFromWorker(const GURL& origin,
                           int64_t worker,
                           int render_process_id,
                           blink::mojom::PushSubscriptionOptionsPtr options,
                           RegisterCallback callback) override;
  void GetSubscriptionInfo(const GURL& origin,
                           int64_t worker,
                           const std::string& sender,
                           const std::string& token,
                           SubscriptionInfoCallback callback) override;
  void Unsubscribe(blink::mojom::PushUnregistrationReason reason,
                   const GURL& origin,
                   int64_t worker,
                   UnregisterCallback callback) override;
  bool SupportNonVisibleMessages() override;
  void DidDeleteServiceWorkerRegistration(const GURL& origin, int64_t worker) override;
  void DidDeleteServiceWorkerDatabase() override;

  // gcm::GCMAppHandler:
  void ShutdownHandler() override;
  void OnStoreReset() override;
  void OnMessage(const std::string& app, const gcm::IncomingMessage& message) override;
  void OnMessagesDeleted(const std::string& app) override;
  void OnSendError(const std::string& app,
                   const gcm::GCMClient::SendErrorDetails& details) override;
  void OnMessageDecryptionFailed(const std::string& app,
                                 const std::string& message,
                                 const std::string& error) override;
  bool CanHandle(const std::string& app) const override;

 private:
  struct Subscription {
    // The name Google's service knows it by, new for each.
    std::string app;
    GURL origin;
    // The service worker's registration, numbered by its workspace's storage.
    int64_t worker = 0;
    // The workspace, "" for the profile's own storage.
    std::string workspace;
    // What the site's server sends to.
    std::string token;
    // The pushes in a row that showed the person nothing.
    int silent = 0;
  };

  // Runs job once the file of subscriptions is read: at once when it is.
  void Loaded(base::OnceClosure job);
  void DidLoad(std::optional<std::string> json);
  void Save();

  // The subscription called app, or null.
  const Subscription* Find(const std::string& app) const;
  std::vector<Subscription> Of(const GURL& origin, int64_t worker) const;
  bool MayNotify(const GURL& origin) const;

  // Subscribes origin's worker in workspace, which may notify.
  void Subscribe(const GURL& origin,
                 int64_t worker,
                 const std::string& workspace,
                 const std::string& key,
                 RegisterCallback callback);
  void DidGetToken(Subscription s,
                   const std::string& sender,
                   RegisterCallback callback,
                   const std::string& token,
                   instance_id::InstanceID::Result result);
  void DidGetKeys(Subscription s, RegisterCallback callback, std::string p256dh, std::string auth);

  // Ends s and empties its worker's record of it, and runs done once its site can't tell it
  // from one that never was.
  void End(const Subscription& s, base::OnceClosure done);
  // Ends s unless its worker still has it.
  void EndIfGone(const Subscription& s);
  // Takes app off the list, and tells the service.
  void Forget(const std::string& app);
  void DidDeliver(const std::string& app, int shown_before, blink::mojom::PushEventStatus status);

  // The worker of app's message has ended, and the site had shown this many notifications before
  // it: counts the message when it showed none and no page of the site's is in front, and tells
  // Go of the third in a row (docs/web-apps.md).
  void CountSilent(const std::string& app, int shown_before);
  int ShownBy(const GURL& origin) const;

  // The client of Google's service, made when first needed. It is connected while something
  // holds it: the subscriptions there are, and those being made or ended.
  instance_id::InstanceIDDriver* Client();
  // A message is done with: Android's app may end (Listen). Nothing elsewhere.
  void Handled();
  void Hold();
  void Release();
#if !BUILDFLAG(IS_ANDROID)
  void SocketFactory(
      mojo::PendingReceiver<network::mojom::ProxyResolvingSocketFactory> receiver);
#endif

  const raw_ptr<content::BrowserContext> context_;
  const base::FilePath dir_;
  // Reads and writes the file of subscriptions, and the client's own.
  const scoped_refptr<base::SequencedTaskRunner> files_;
  bool loading_ = false;
  bool loaded_ = false;
  std::vector<base::OnceClosure> waiting_;
  std::vector<Subscription> subscriptions_;
  // Those the service is being told have ended.
  std::set<std::string> ending_;
  int holds_ = 0;
#if BUILDFLAG(IS_ANDROID)
  base::RepeatingClosure handled_;
#else
  std::unique_ptr<os_crypt_async::OSCryptAsync> crypt_;
#endif
  std::unique_ptr<gcm::GCMDriver> driver_;
  std::unique_ptr<instance_id::InstanceIDDriver> ids_;
  base::WeakPtrFactory<Push> weak_factory_{this};
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_PUSH_H_
