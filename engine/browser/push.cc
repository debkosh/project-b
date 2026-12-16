#include "project_b/engine/browser/push.h"

#include <algorithm>
#include <array>
#include <set>
#include <utility>

#include "base/barrier_closure.h"
#include "base/files/file_util.h"
#include "base/files/important_file_writer.h"
#include "base/functional/bind.h"
#include "base/functional/callback_helpers.h"
#include "base/json/json_reader.h"
#include "base/json/json_writer.h"
#include "base/logging.h"
#include "base/strings/string_number_conversions.h"
#include "base/task/bind_post_task.h"
#include "base/task/thread_pool.h"
#include "base/time/time.h"
#include "base/values.h"
#include "components/gcm_driver/gcm_driver.h"
#include "components/gcm_driver/instance_id/instance_id_driver.h"
#include "components/push_messaging/app_identifier.h"
#include "components/push_messaging/push_messaging_utils.h"
#include "components/version_info/channel.h"
#include "content/public/browser/browser_context.h"
#include "content/public/browser/browser_task_traits.h"
#include "content/public/browser/browser_thread.h"
#include "content/public/browser/child_process_security_policy.h"
#include "content/public/browser/network_service_instance.h"
#include "content/public/browser/permission_controller.h"
#include "content/public/browser/permission_descriptor_util.h"
#include "content/public/browser/permission_request_description.h"
#include "content/public/browser/permission_result.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/render_process_host.h"
#include "content/public/browser/storage_partition.h"
#include "content/public/browser/visibility.h"
#include "content/public/browser/web_contents.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/notifications.h"
#include "project_b/engine/browser/page_tab.h"
#include "project_b/engine/browser/storage_scope.h"
#include "services/network/public/cpp/shared_url_loader_factory.h"
#include "services/network/public/mojom/network_context.mojom.h"
#include "third_party/blink/public/common/permissions/permission_utils.h"
#include "third_party/blink/public/mojom/push_messaging/push_messaging.mojom.h"
#include "third_party/blink/public/mojom/push_messaging/push_messaging_status.mojom.h"
#include "url/origin.h"

#if BUILDFLAG(IS_ANDROID)
#include "components/gcm_driver/gcm_driver_android.h"
#else
#include "components/gcm_driver/gcm_client_factory.h"
#include "components/gcm_driver/gcm_desktop_utils.h"
#include "components/os_crypt/async/browser/key_provider.h"
#include "components/os_crypt/async/browser/os_crypt_async.h"
#include "components/os_crypt/async/common/algorithm.mojom.h"
#endif

namespace project_b {

namespace {

using blink::mojom::PushRegistrationStatus;
using instance_id::InstanceID;

// What our subscriptions go by at Google's service, beside the version, as Chrome's do by a
// name of this form.
[[maybe_unused]] constexpr char kProduct[] = "dev.projectb.browser";

#if !BUILDFLAG(IS_ANDROID)
// The client seals one thing it keeps, the token this copy signs in to the service with. The
// keys that open the messages it keeps as they are, in the same folder, and the cookies are
// beside them (ConfigureNetworkContextParams), so sealing the token guards nothing, and a key
// of the keychain's would ask the person for it and, refused, lose every subscription. The key
// is a fixed one, as Chromium's own is on a Linux with no keyring.
class FixedKey : public os_crypt_async::KeyProvider {
 public:
  void GetKey(KeyCallback callback) override {
    static constexpr std::array<uint8_t, os_crypt_async::Encryptor::Key::kAES256GCMKeySize> kKey = {
        'p', 'r', 'o', 'j', 'e', 'c', 't', '-', 'b'};
    std::move(callback).Run("pb", os_crypt_async::Encryptor::Key(
                                      kKey, os_crypt_async::mojom::Algorithm::kAES256GCM));
  }
  bool UseForEncryption() override { return true; }
};
#endif

// The pushes in a row that show nothing until the person is told.
constexpr int kSilentTold = 3;

std::vector<uint8_t> Bytes(const std::string& s) {
  return std::vector<uint8_t>(s.begin(), s.end());
}

void Refuse(content::PushMessagingService::RegisterCallback callback, PushRegistrationStatus why) {
  std::move(callback).Run(std::string(), GURL(), std::nullopt, {}, {}, why);
}

}  // namespace

Push::Push(content::BrowserContext* context, const base::FilePath& dir)
    : context_(context),
      dir_(dir),
      files_(base::ThreadPool::CreateSequencedTaskRunner(
          {base::MayBlock(), base::TaskPriority::USER_VISIBLE,
           base::TaskShutdownBehavior::BLOCK_SHUTDOWN})) {}

Push::~Push() {
  weak_factory_.InvalidateWeakPtrs();
  if (driver_) {
    if (holds_ > 0) {
      driver_->RemoveAppHandler(push_messaging::kAppIdentifierPrefix);
    }
    driver_->Shutdown();
  }
}

void Push::Check() {
  if (!loaded_) {
    Loaded(base::BindOnce(&Push::Check, weak_factory_.GetWeakPtr()));
    return;
  }
  for (const Subscription& s : std::vector<Subscription>(subscriptions_)) {
    if (!MayNotify(s.origin)) {
      End(s, base::DoNothing());
    }
  }
}

// ---- The subscriptions there are, in a file of the profile's ----

void Push::Loaded(base::OnceClosure job) {
  if (loaded_) {
    std::move(job).Run();
    return;
  }
  waiting_.push_back(std::move(job));
  if (loading_) {
    return;
  }
  loading_ = true;
  files_->PostTaskAndReplyWithResult(
      FROM_HERE,
      base::BindOnce(
          [](const base::FilePath& path) -> std::optional<std::string> {
            std::string json;
            if (!base::ReadFileToString(path, &json)) {
              return std::nullopt;
            }
            return json;
          },
          dir_.AppendASCII("push.json")),
      base::BindOnce(&Push::DidLoad, weak_factory_.GetWeakPtr()));
}

void Push::DidLoad(std::optional<std::string> json) {
  if (json) {
    std::optional<base::DictValue> file = base::JSONReader::ReadDict(*json, base::JSON_PARSE_RFC);
    const base::ListValue* list = file ? file->FindList("subscriptions") : nullptr;
    if (!list) {
      LOG(ERROR) << "push: the file of subscriptions doesn't read";
    } else {
      for (const base::Value& v : *list) {
        if (!v.is_dict()) {
          continue;
        }
        const base::DictValue& d = v.GetDict();
        Subscription s;
        auto text = [&](const char* name) {
          const std::string* t = d.FindString(name);
          return t ? *t : std::string();
        };
        s.app = text("app");
        s.origin = GURL(text("origin"));
        s.workspace = text("workspace");
        s.token = text("token");
        s.silent = d.FindInt("silent").value_or(0);
        if (s.app.empty() || !s.origin.is_valid() ||
            !base::StringToInt64(text("worker"), &s.worker)) {
          continue;
        }
        subscriptions_.push_back(std::move(s));
        Hold();
      }
    }
  }
  loaded_ = true;
  for (base::OnceClosure& job : std::exchange(waiting_, {})) {
    std::move(job).Run();
  }
}

void Push::Save() {
  base::ListValue list;
  for (const Subscription& s : subscriptions_) {
    list.Append(base::DictValue()
                    .Set("app", s.app)
                    .Set("origin", s.origin.spec())
                    .Set("worker", base::NumberToString(s.worker))
                    .Set("workspace", s.workspace)
                    .Set("token", s.token)
                    .Set("silent", s.silent));
  }
  std::string json =
      base::WriteJson(base::DictValue().Set("subscriptions", std::move(list))).value_or("");
  files_->PostTask(FROM_HERE, base::BindOnce(
                                  [](const base::FilePath& path, const std::string& json) {
                                    if (!base::ImportantFileWriter::WriteFileAtomically(path, json)) {
                                      LOG(ERROR) << "push: the subscriptions weren't saved";
                                    }
                                  },
                                  dir_.AppendASCII("push.json"), std::move(json)));
}

const Push::Subscription* Push::Find(const std::string& app) const {
  for (const Subscription& s : subscriptions_) {
    if (s.app == app) {
      return &s;
    }
  }
  return nullptr;
}

bool Push::MayNotify(const GURL& origin) const {
  return context_->GetPermissionController()
             ->GetPermissionResultForOriginWithoutContext(
                 content::PermissionDescriptorUtil::CreatePermissionDescriptorForPermissionType(
                     blink::PermissionType::NOTIFICATIONS),
                 url::Origin::Create(origin))
             .status == blink::mojom::PermissionStatus::GRANTED;
}

std::vector<Push::Subscription> Push::Of(const GURL& origin, int64_t worker) const {
  std::vector<Subscription> of;
  for (const Subscription& s : subscriptions_) {
    if (s.origin == origin && s.worker == worker) {
      of.push_back(s);
    }
  }
  return of;
}

// ---- Subscribing ----

void Push::SubscribeFromDocument(const GURL& origin,
                                 int64_t worker,
                                 int render_process_id,
                                 int render_frame_id,
                                 blink::mojom::PushSubscriptionOptionsPtr options,
                                 bool user_gesture,
                                 RegisterCallback callback) {
  auto* frame = content::RenderFrameHost::FromID(render_process_id, render_frame_id);
  if (!frame) {
    Refuse(std::move(callback), PushRegistrationStatus::RENDERER_SHUTDOWN);
    return;
  }
  // A site must say that each push shows the person something, as Chrome has it.
  if (!options->user_visible_only || frame->GetLastCommittedOrigin().GetURL() != origin) {
    Refuse(std::move(callback), PushRegistrationStatus::PERMISSION_DENIED);
    return;
  }
  const std::string workspace = WorkspaceOf(frame->GetStoragePartition()->GetConfig());
  std::string key(options->application_server_key.begin(), options->application_server_key.end());
  context_->GetPermissionController()->RequestPermissionFromCurrentDocument(
      frame,
      content::PermissionRequestDescription(
          content::PermissionDescriptorUtil::CreatePermissionDescriptorForPermissionType(
              blink::PermissionType::NOTIFICATIONS),
          user_gesture),
      base::BindOnce(
          [](base::WeakPtr<Push> self, const GURL& origin, int64_t worker,
             const std::string& workspace, const std::string& key, RegisterCallback callback,
             content::PermissionResult result) {
            if (!self || result.status != blink::mojom::PermissionStatus::GRANTED) {
              Refuse(std::move(callback), PushRegistrationStatus::PERMISSION_DENIED);
              return;
            }
            self->Subscribe(origin, worker, workspace, key, std::move(callback));
          },
          weak_factory_.GetWeakPtr(), origin, worker, workspace, std::move(key),
          std::move(callback)));
}

void Push::SubscribeFromWorker(const GURL& origin,
                               int64_t worker,
                               int render_process_id,
                               blink::mojom::PushSubscriptionOptionsPtr options,
                               RegisterCallback callback) {
  auto* process = content::RenderProcessHost::FromID(render_process_id);
  if (!process) {
    Refuse(std::move(callback), PushRegistrationStatus::RENDERER_SHUTDOWN);
    return;
  }
  if (!options->user_visible_only || !MayNotify(origin)) {
    Refuse(std::move(callback), PushRegistrationStatus::PERMISSION_DENIED);
    return;
  }
  Subscribe(origin, worker, WorkspaceOf(process->GetStoragePartition()->GetConfig()),
            std::string(options->application_server_key.begin(),
                        options->application_server_key.end()),
            std::move(callback));
}

void Push::Subscribe(const GURL& origin,
                     int64_t worker,
                     const std::string& workspace,
                     const std::string& key,
                     RegisterCallback callback) {
  if (!push_messaging::IsVapidKey(key)) {
    Refuse(std::move(callback), PushRegistrationStatus::UNSUPPORTED_GCM_SENDER_ID);
    return;
  }
  if (!loaded_) {
    Loaded(base::BindOnce(&Push::Subscribe, weak_factory_.GetWeakPtr(), origin, worker, workspace,
                          key, std::move(callback)));
    return;
  }
  Subscription s;
  s.origin = origin;
  s.worker = worker;
  s.workspace = workspace;
  for (const Subscription& old : subscriptions_) {
    if (old.origin == origin && old.worker == worker && old.workspace == workspace) {
      s.app = old.app;
    }
  }
  if (s.app.empty()) {
    s.app = push_messaging::AppIdentifier::Generate(origin, worker).app_id();
  }
  const std::string sender = push_messaging::NormalizeSenderInfo(key);
  // Held until the site has its answer: DidGetToken or DidGetKeys lets go.
  Hold();
  InstanceID* id = Client()->GetInstanceID(s.app);
  id->GetToken(sender, instance_id::kGCMScope, base::TimeDelta(), {},
               base::BindOnce(&Push::DidGetToken, weak_factory_.GetWeakPtr(), s, sender,
                              std::move(callback)));
}

void Push::DidGetToken(Subscription s,
                       const std::string& sender,
                       RegisterCallback callback,
                       const std::string& token,
                       InstanceID::Result result) {
  if (result != InstanceID::SUCCESS) {
    LOG(WARNING) << "push: the service gave no subscription: " << static_cast<int>(result);
    Refuse(std::move(callback), result == InstanceID::NETWORK_ERROR
                                    ? PushRegistrationStatus::NETWORK_ERROR
                                    : PushRegistrationStatus::SERVICE_ERROR);
    Release();
    return;
  }
  s.token = token;
  Client()->GetInstanceID(s.app)->GetEncryptionInfo(
      sender, base::BindOnce(&Push::DidGetKeys, weak_factory_.GetWeakPtr(), s,
                             std::move(callback)));
}

void Push::DidGetKeys(Subscription s,
                      RegisterCallback callback,
                      std::string p256dh,
                      std::string auth) {
  if (p256dh.empty()) {
    Refuse(std::move(callback), PushRegistrationStatus::PUBLIC_KEY_UNAVAILABLE);
    Release();
    return;
  }
  // The hold of the subscribing becomes the subscription's, unless it had one.
  if (std::erase_if(subscriptions_, [&](const Subscription& old) { return old.app == s.app; })) {
    Release();
  }
  subscriptions_.push_back(s);
  Save();
  std::move(callback).Run(s.token,
                          push_messaging::CreateEndpoint(version_info::Channel::STABLE, s.token),
                          std::nullopt, Bytes(p256dh), Bytes(auth),
                          PushRegistrationStatus::SUCCESS_FROM_PUSH_SERVICE);
}

void Push::GetSubscriptionInfo(const GURL& origin,
                               int64_t worker,
                               const std::string& sender,
                               const std::string& token,
                               SubscriptionInfoCallback callback) {
  if (!loaded_) {
    Loaded(base::BindOnce(&Push::GetSubscriptionInfo, weak_factory_.GetWeakPtr(), origin, worker,
                          sender, token, std::move(callback)));
    return;
  }
  // The token is the one the worker's own record has, so it tells its workspace's.
  for (const Subscription& s : Of(origin, worker)) {
    if (s.token != token) {
      continue;
    }
    Client()->GetInstanceID(s.app)->GetEncryptionInfo(
        push_messaging::NormalizeSenderInfo(sender),
        base::BindOnce(
            [](const std::string& token, SubscriptionInfoCallback callback, std::string p256dh,
               std::string auth) {
              std::move(callback).Run(
                  !p256dh.empty(), /*user_visible_only=*/true,
                  push_messaging::CreateEndpoint(version_info::Channel::STABLE, token),
                  std::nullopt, Bytes(p256dh), Bytes(auth));
            },
            token, std::move(callback)));
    return;
  }
  std::move(callback).Run(false, false, GURL(), std::nullopt, {}, {});
}

bool Push::SupportNonVisibleMessages() {
  return false;
}

// ---- Ending one ----

// Content doesn't say whose workspace's worker it is. Of several it is one whose process may
// use the site's data, which is what content asks of a caller; with the site open in more than
// one, each of those ends (docs/web-apps.md).
void Push::Unsubscribe(blink::mojom::PushUnregistrationReason reason,
                       const GURL& origin,
                       int64_t worker,
                       UnregisterCallback callback) {
  if (!loaded_) {
    Loaded(base::BindOnce(&Push::Unsubscribe, weak_factory_.GetWeakPtr(), reason, origin, worker,
                          std::move(callback)));
    return;
  }
  std::vector<Subscription> ending = Of(origin, worker);
  if (ending.size() != 1) {
    std::set<std::string> open;
    auto* policy = content::ChildProcessSecurityPolicy::GetInstance();
    for (auto it = content::RenderProcessHost::AllHostsIterator(); !it.IsAtEnd(); it.Advance()) {
      content::RenderProcessHost* process = it.GetCurrentValue();
      if (process->GetBrowserContext() == context_ &&
          policy->CanAccessDataForOrigin(process->GetDeprecatedID(), url::Origin::Create(origin))) {
        open.insert(WorkspaceOf(process->GetStoragePartition()->GetConfig()));
      }
    }
    if (ending.empty()) {
      // We have none: the worker's record is of one we lost, and goes.
      for (const std::string& workspace : open) {
        StorageScope scope(WorkspacePartition(context_, workspace));
        ClearPushSubscriptionId(context_, origin, worker, base::DoNothing());
      }
      std::move(callback).Run(blink::mojom::PushUnregistrationStatus::SUCCESS_WAS_NOT_REGISTERED);
      return;
    }
    std::erase_if(ending, [&](const Subscription& s) { return !open.contains(s.workspace); });
    if (ending.empty()) {
      ending = Of(origin, worker);
    }
  }
  auto done = base::BarrierClosure(
      ending.size(),
      base::BindOnce(std::move(callback),
                     blink::mojom::PushUnregistrationStatus::SUCCESS_UNREGISTERED));
  for (const Subscription& s : ending) {
    End(s, done);
  }
}

void Push::End(const Subscription& s, base::OnceClosure done) {
  Forget(s.app);
  StorageScope scope(WorkspacePartition(context_, s.workspace));
  ClearPushSubscriptionId(context_, s.origin, s.worker, std::move(done));
}

// Off the list first, so nothing it is sent from now on is delivered, whether or not the
// service hears that it ended.
void Push::Forget(const std::string& app) {
  if (!ending_.insert(app).second) {
    return;  // The first telling's end would drop a second one, and its hold with it.
  }
  const bool had = Find(app) != nullptr;
  if (had) {
    std::erase_if(subscriptions_, [&](const Subscription& s) { return s.app == app; });
    Save();
  } else {
    Hold();
  }
  Client()->GetInstanceID(app)->DeleteID(base::BindPostTaskToCurrentDefault(base::BindOnce(
      [](base::WeakPtr<Push> self, const std::string& app, InstanceID::Result result) {
        if (!self) {
          return;
        }
        // Posted, as this deletes what called.
        self->ids_->RemoveInstanceID(app);
        self->ending_.erase(app);
        self->Release();
      },
      weak_factory_.GetWeakPtr(), app)));
}

void Push::EndIfGone(const Subscription& s) {
  StorageScope scope(WorkspacePartition(context_, s.workspace));
  GetSWData(context_, s.origin, s.worker,
            base::BindOnce(
                [](base::WeakPtr<Push> self, const std::string& app, const std::string& sender,
                   const std::string& token) {
                  const Subscription* s = self ? self->Find(app) : nullptr;
                  if (s && s->token != token) {
                    self->Forget(app);
                  }
                },
                weak_factory_.GetWeakPtr(), s.app));
}

// A worker removed, or a whole storage wiped, in a workspace content doesn't name: the
// subscriptions that went with it are those whose worker has no record of them now.
void Push::DidDeleteServiceWorkerRegistration(const GURL& origin, int64_t worker) {
  if (!loaded_) {
    Loaded(base::BindOnce(&Push::DidDeleteServiceWorkerRegistration, weak_factory_.GetWeakPtr(),
                          origin, worker));
    return;
  }
  for (const Subscription& s : Of(origin, worker)) {
    EndIfGone(s);
  }
}

void Push::DidDeleteServiceWorkerDatabase() {
  if (!loaded_) {
    Loaded(base::BindOnce(&Push::DidDeleteServiceWorkerDatabase, weak_factory_.GetWeakPtr()));
    return;
  }
  for (const Subscription& s : std::vector<Subscription>(subscriptions_)) {
    EndIfGone(s);
  }
}

// ---- What arrives ----

bool Push::CanHandle(const std::string& app) const {
  return app.starts_with(push_messaging::kAppIdentifierPrefix);
}

void Push::OnMessage(const std::string& app, const gcm::IncomingMessage& message) {
  const Subscription* found = Find(app);
  if (!found) {
    // One ended while the service couldn't be told: it is told again.
    Forget(app);
    Handled();
    return;
  }
  const Subscription s = *found;
  if (!MayNotify(s.origin)) {
    End(s, base::DoNothing());
    Handled();
    return;
  }
  std::optional<std::string> payload;
  if (message.decrypted) {
    payload = message.raw_data;
  }
  StorageScope scope(WorkspacePartition(context_, s.workspace));
  context_->DeliverPushMessage(
      s.origin, s.worker, message.message_id, std::move(payload),
      /*record_network_requests=*/false,
      base::BindOnce(&Push::DidDeliver, weak_factory_.GetWeakPtr(), app, ShownBy(s.origin)));
}

#if BUILDFLAG(IS_ANDROID)
void Push::Listen(base::OnceClosure ready, base::RepeatingClosure handled) {
  handled_ = std::move(handled);
  Client();
  Loaded(std::move(ready));
}
#endif

void Push::Handled() {
#if BUILDFLAG(IS_ANDROID)
  if (handled_) {
    handled_.Run();
  }
#endif
}

void Push::DidDeliver(const std::string& app,
                      int shown_before,
                      blink::mojom::PushEventStatus status) {
  Handled();
  std::optional<blink::mojom::PushUnregistrationReason> reason;
  if (push_messaging::WasPushSuccessful(status, reason)) {
    CountSilent(app, shown_before);
    return;
  }
  LOG(WARNING) << "push: a message wasn't delivered: " << static_cast<int>(status);
  const Subscription* s = Find(app);
  if (reason && s) {
    End(Subscription(*s), base::DoNothing());
  }
}

void Push::CountSilent(const std::string& app, int shown_before) {
  auto s = std::ranges::find(subscriptions_, app, &Subscription::app);
  if (s == subscriptions_.end()) {
    return;
  }
  const bool seen =
      ShownBy(s->origin) > shown_before ||
      std::ranges::any_of(Engine::Get()->tabs(), [&](const auto& tab) {
        content::WebContents* page = tab.second->contents();
        return tab.second->workspace() == s->workspace &&
               page->GetVisibility() == content::Visibility::VISIBLE &&
               url::IsSameOriginWith(page->GetLastCommittedURL(), s->origin);
      });
  const int before = s->silent;
  s->silent = seen ? 0 : before + 1;
  if (!seen) {
    LOG(WARNING) << "push: a push showed nothing, " << s->silent << " in a row";
  }
  if (s->silent == kSilentTold) {
    s->silent = 0;
    hooks::Args args;
    args.Str(url::Origin::Create(s->origin).Serialize());
    hooks::Fire(PB_EVENT_SILENT_PUSHES, args);
  }
  if (s->silent != before) {
    Save();
  }
}

int Push::ShownBy(const GURL& origin) const {
  return static_cast<Notifications*>(context_->GetPlatformNotificationService())->ShownBy(origin);
}

void Push::OnMessageDecryptionFailed(const std::string& app,
                                     const std::string& message,
                                     const std::string& error) {
  LOG(WARNING) << "push: a message didn't open: " << error;
  Handled();
}

void Push::OnMessagesDeleted(const std::string& app) {}

void Push::OnSendError(const std::string& app, const gcm::GCMClient::SendErrorDetails& details) {}

void Push::ShutdownHandler() {}

// The client lost what it kept, and with it every subscription.
void Push::OnStoreReset() {
  LOG(ERROR) << "push: the client's store was reset, with " << subscriptions_.size()
             << " subscriptions";
  for (const Subscription& s : std::exchange(subscriptions_, {})) {
    StorageScope scope(WorkspacePartition(context_, s.workspace));
    ClearPushSubscriptionId(context_, s.origin, s.worker, base::DoNothing());
    // Posted, as letting go of the last one takes us off the list the client is walking.
    base::SequencedTaskRunner::GetCurrentDefault()->PostTask(
        FROM_HERE, base::BindOnce(&Push::Release, weak_factory_.GetWeakPtr()));
  }
  Save();
}

// ---- The client ----

instance_id::InstanceIDDriver* Push::Client() {
  if (!ids_) {
#if BUILDFLAG(IS_ANDROID)
    // Google Play services has the connection; Java hands over what it brings.
    driver_ = std::make_unique<gcm::GCMDriverAndroid>(dir_.AppendASCII("Push"), files_,
                                                      /*enabled=*/true);
#else
    std::vector<std::pair<os_crypt_async::OSCryptAsync::Precedence,
                          std::unique_ptr<os_crypt_async::KeyProvider>>>
        keys;
    keys.emplace_back(0u, std::make_unique<FixedKey>());
    crypt_ = std::make_unique<os_crypt_async::OSCryptAsync>(std::move(keys));
    driver_ = gcm::CreateGCMDriverDesktop(
        std::make_unique<gcm::GCMClientFactory>(), dir_.AppendASCII("Push"),
        // Asked for on the IO thread.
        base::BindPostTask(
            content::GetUIThreadTaskRunner({}),
            base::BindRepeating(&Push::SocketFactory, weak_factory_.GetWeakPtr())),
        context_->GetDefaultStoragePartition()->GetURLLoaderFactoryForBrowserProcess(),
        content::GetNetworkConnectionTracker(), version_info::Channel::STABLE, kProduct,
        content::GetUIThreadTaskRunner({}), content::GetIOThreadTaskRunner({}), files_,
        crypt_.get());
#endif
    ids_ = std::make_unique<instance_id::InstanceIDDriver>(driver_.get());
  }
  return ids_.get();
}

#if !BUILDFLAG(IS_ANDROID)
void Push::SocketFactory(
    mojo::PendingReceiver<network::mojom::ProxyResolvingSocketFactory> receiver) {
  context_->GetDefaultStoragePartition()->GetNetworkContext()->CreateProxyResolvingSocketFactory(
      std::move(receiver));
}
#endif

void Push::Hold() {
  if (holds_++ == 0) {
    Client();
    driver_->AddAppHandler(push_messaging::kAppIdentifierPrefix, this);
  }
}

void Push::Release() {
  if (--holds_ == 0) {
    driver_->RemoveAppHandler(push_messaging::kAppIdentifierPrefix);
  }
}

}  // namespace project_b
