#include "project_b/engine/extensions/browser/api_client.h"

#include <optional>
#include <utility>
#include <vector>

#include "base/memory/raw_ref.h"
#include "base/values.h"
#include "build/build_config.h"
#include "components/safe_browsing/buildflags.h"
#include "components/value_store/quota_enforcer.h"
#include "components/value_store/value_store_factory.h"
#include "content/public/browser/browser_context.h"
#include "content/public/browser/web_contents.h"
#include "extensions/browser/api/cookies/cookies_api_delegate.h"
#include "extensions/browser/api/messaging/messaging_delegate.h"
#include "extensions/browser/api/storage/settings_namespace.h"
#include "extensions/browser/api/storage/value_store_cache.h"
#include "extensions/browser/api/storage/value_store_util.h"
#include "extensions/browser/api/webstore_private/webstore_private_api_delegate.h"
#include "extensions/browser/supervised_user_extensions_delegate.h"
#include "extensions/common/api/storage.h"
#include "extensions/common/extension.h"
#include "project_b/engine/abi/pb_extensions_abi.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/extensions/browser/go_function.h"
#include "project_b/engine/extensions/browser/management_delegate.h"

namespace project_b {

namespace {

// Messages between a tab's content script and its extension name the tab by Go's id.
class MessagingDelegate : public extensions::MessagingDelegate {
  // The tab a message's sender is in, as chrome.tabs.Tab, which is Go's to describe.
  std::optional<base::DictValue> MaybeGetTabInfo(
      content::WebContents* web_contents) override {
    const int64_t tab = hooks::TabOf(web_contents);
    if (tab <= 0) {
      return std::nullopt;
    }
    base::ListValue args;
    args.Append(static_cast<int>(tab));
    GoAnswer answer = AskGo(std::string(), "tabs.get", args, 0);
    if (!answer.result || !answer.result->is_dict()) {
      return std::nullopt;
    }
    return std::move(*answer.result).TakeDict();
  }

  content::WebContents* GetWebContentsByTabId(
      content::BrowserContext* browser_context,
      int tab_id) override {
    return Engine::Get()->WebTabContents(tab_id);
  }
};

// chrome.cookies has the profile's own cookies, Main's, and that is the one store there is.
// Every web tab is listed in it, another workspace's too: an extension isn't told which
// workspace a tab is in.
class CookiesDelegate : public extensions::CookiesApiDelegate {
  std::vector<CookieStoreContext> GetCookieStoreContexts(
      content::BrowserContext& context,
      bool include_incognito) override {
    base::ListValue args;
    args.Append(base::DictValue());
    GoAnswer answer = AskGo(std::string(), "tabs.query", args, 0);
    std::vector<int> ids;
    if (answer.result && answer.result->is_list()) {
      for (const base::Value& tab : answer.result->GetList()) {
        std::optional<int> id =
            tab.is_dict() ? tab.GetDict().FindInt("id") : std::nullopt;
        if (id) {
          ids.push_back(*id);
        }
      }
    }
    std::vector<CookieStoreContext> stores;
    stores.push_back(
        {raw_ref<content::BrowserContext>(context), std::move(ids)});
    return stores;
  }
};

// chrome.storage.sync, kept in the profile and on no other device, as Chrome keeps it for a
// person who isn't signed in, with Chrome's limits.
class SyncStorage : public extensions::ValueStoreCache {
 public:
  explicit SyncStorage(scoped_refptr<value_store::ValueStoreFactory> factory)
      : factory_(std::move(factory)) {}

  void RunWithValueStoreForExtension(
      StorageCallback callback,
      scoped_refptr<const extensions::Extension> extension) override {
    std::unique_ptr<value_store::QuotaEnforcer>& store =
        stores_[extension->id()];
    if (!store) {
      store = extensions::value_store_util::CreateSettingsStore(
          extensions::settings_namespace::SYNC, kModel, extension->id(),
          factory_);
      store->SetQuotaLimits(
          {static_cast<size_t>(extensions::api::storage::sync::QUOTA_BYTES),
           static_cast<size_t>(
               extensions::api::storage::sync::QUOTA_BYTES_PER_ITEM),
           static_cast<size_t>(extensions::api::storage::sync::MAX_ITEMS)});
    }
    std::move(callback).Run(store.get());
  }

  void DeleteStorageSoon(const extensions::ExtensionId& id) override {
    stores_.erase(id);
    extensions::value_store_util::DeleteValueStore(
        extensions::settings_namespace::SYNC, kModel, id, factory_);
  }

 private:
  static constexpr auto kModel =
      extensions::value_store_util::ModelType::EXTENSION;
  const scoped_refptr<value_store::ValueStoreFactory> factory_;
  std::map<std::string, std::unique_ptr<value_store::QuotaEnforcer>> stores_;
};

// What chrome.webstorePrivate, the API a store's page installs with, asks the browser
// beyond the install itself: allowlists, the signed-in account, Safe Browsing and
// enterprise promotion. We have none of them, and each answer says so.
class WebstoreDelegate : public extensions::WebstorePrivateAPIDelegate {
  std::vector<KeyedServiceBaseFactory*> GetWebStoreAPIFactoryDependencies()
      override {
    return {};
  }
  extensions::ExtensionAllowlist* GetExtensionAllowlist(
      content::BrowserContext* context) override {
    return nullptr;
  }
  signin::IdentityManager* GetIdentityManager(
      content::BrowserContext* context) override {
    return nullptr;
  }
  void ShowExtensionInstallBlockedDialog(
      content::WebContents* web_contents,
      const extensions::Extension* extension,
      const std::u16string& custom_error_message,
      const gfx::ImageSkia& icon,
      base::OnceClosure done_callback) override {}
  void ShowExtensionInstallFrictionDialog(
      content::WebContents* web_contents,
      base::OnceCallback<void(bool)> callback) override {}
#if BUILDFLAG(IS_ANDROID)
  // A supervised account's question, which the app has none of.
  void ShowExtensionInstallAskParentDialog(
      content::WebContents* web_contents,
      base::OnceClosure cancel_callback,
      base::OnceClosure approve_callback) override {
    std::move(cancel_callback).Run();
  }
#endif
  void ReportFrictionAcceptedEvent(content::BrowserContext* context) override {}
#if BUILDFLAG(SAFE_BROWSING_AVAILABLE)
  bool IsSafeBrowsingEnabledAndReady(
      content::BrowserContext* context) override {
    return false;
  }
  safe_browsing::SafeBrowsingNavigationObserverManager*
  GetSafeBrowsingNavigationObserverManager(
      content::BrowserContext* context) override {
    return nullptr;
  }
#endif
  std::unique_ptr<enterprise_promotion::PromotionEligibilityChecker>
  CreatePromotionEligibilityChecker(content::BrowserContext* context,
                                    bool dismissed_banner_pref,
                                    bool feature_enabled) override {
    return nullptr;
  }
};

}  // namespace

ExtensionsAPIClient::ExtensionsAPIClient()
    : messaging_delegate_(std::make_unique<MessagingDelegate>()),
      cookies_delegate_(std::make_unique<CookiesDelegate>()),
      webstore_delegate_(std::make_unique<WebstoreDelegate>()) {}

ExtensionsAPIClient::~ExtensionsAPIClient() = default;

// The caller owns what is put in its map.
void ExtensionsAPIClient::AddAdditionalValueStoreCaches(
    content::BrowserContext* context,
    const scoped_refptr<value_store::ValueStoreFactory>& factory,
    extensions::SettingsChangedCallback observer,
    std::map<extensions::settings_namespace::Namespace,
             raw_ptr<extensions::ValueStoreCache, DanglingUntriaged>>* caches) {
  (*caches)[extensions::settings_namespace::SYNC] = new SyncStorage(factory);
}

// declarativeNetRequest counts the requests an extension's rules block in each tab, for
// an extension that asked to show the count on its button. Go draws the button.
void ExtensionsAPIClient::UpdateActionCount(
    content::BrowserContext* context,
    const extensions::ExtensionId& extension_id,
    int tab_id,
    int action_count,
    bool clear_badge_text) {
  hooks::Args args;
  args.Str(extension_id);
  args.Int(tab_id);
  args.Int(action_count);
  hooks::Fire(PB_EVENT_EXTENSION_BLOCKED_COUNT, args);
}

extensions::MessagingDelegate* ExtensionsAPIClient::GetMessagingDelegate() {
  return messaging_delegate_.get();
}

extensions::CookiesApiDelegate* ExtensionsAPIClient::GetCookiesApiDelegate() {
  return cookies_delegate_.get();
}

// chrome.management takes ownership of what this returns.
extensions::ManagementAPIDelegate*
ExtensionsAPIClient::CreateManagementAPIDelegate() const {
  return new ManagementDelegate();
}

// An install from a store's page asks whether the user is a child who needs a parent's
// yes. There are no accounts, so nobody is.
std::unique_ptr<extensions::SupervisedUserExtensionsDelegate>
ExtensionsAPIClient::CreateSupervisedUserExtensionsDelegate(
    content::BrowserContext* browser_context) const {
  class NoChildren : public extensions::SupervisedUserExtensionsDelegate {
    bool IsChild() const override { return false; }
  };
  return std::make_unique<NoChildren>();
}

extensions::WebstorePrivateAPIDelegate*
ExtensionsAPIClient::GetWebstorePrivateAPIDelegate() {
  return webstore_delegate_.get();
}

}  // namespace project_b
