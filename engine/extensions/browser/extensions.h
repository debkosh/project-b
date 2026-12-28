#ifndef PROJECT_B_ENGINE_EXTENSIONS_BROWSER_EXTENSIONS_H_
#define PROJECT_B_ENGINE_EXTENSIONS_BROWSER_EXTENSIONS_H_

#include <cstdint>
#include <map>
#include <memory>
#include <set>
#include <string>
#include <vector>

#include "base/files/file_path.h"
#include "base/memory/raw_ptr.h"
#include "base/memory/weak_ptr.h"
#include "extensions/browser/extension_install_prompt_client.h"
#include "extensions/browser/extension_registrar.h"
#include "extensions/browser/extension_registry_observer.h"
#include "extensions/browser/permissions_manager.h"
#include "project_b/engine/abi/pb_extensions_abi.h"
#include "ui/gfx/geometry/rect_f.h"
#include "url/gurl.h"

class PrefService;

namespace content {
class WebContents;
}

namespace custom_handlers {
class ProtocolHandlerRegistry;
}

namespace extensions {
class Blocklist;
class CrxInstallError;
class CrxInstaller;
class InstallStageTracker;
class InstallTracker;
class InstallVerifier;
class SharedModuleService;
}  // namespace extensions

namespace network {
class SimpleURLLoader;
}

namespace project_b {

class ExtensionPopup;
class ExtensionUpdates;
class ExtensionsBrowserClient;

// Every tab is in the one window, which Chrome's API knows by this id.
inline constexpr int kWindowId = 1;

// Opens a URL in a new tab, as a page asking for one does: the engine makes the tab, in
// the first workspace, and tells Go.
void OpenTab(const GURL& url);

// The extension runtime, as Go sees it: Chromium's //extensions for one profile. It is
// what PBExtensionCalls reaches, and it is where //extensions' registrar asks about
// installs. What is installed is kept in the profile by //extensions itself
// (extension-prefs.json and the Extensions folder), and loaded again here at start.
class Extensions : public extensions::ExtensionRegistryObserver,
                   public extensions::PermissionsManager::Observer,
                   public extensions::ExtensionRegistrar::Delegate {
 public:
  explicit Extensions(content::BrowserContext* browser_context);
  Extensions(const Extensions&) = delete;
  Extensions& operator=(const Extensions&) = delete;
  ~Extensions() override;

  static Extensions* Get();
  // The table handed to Go. Lives as long as the process.
  static const PBExtensionCalls* Calls();

  // What Go asks, as engine.Extensions in core/engine/extensions.go describes.
  void Install(const base::FilePath& path);
  void InstallFromStore(const std::string& id);
  void AnswerInstallPrompt(int64_t prompt, bool accept);
  // How an install a store's page began ended. Go hears of one that failed, with no path.
  void OnStorePageInstalled(
      const std::string& id,
      const std::optional<extensions::CrxInstallError>& error);
  void LoadUnpacked(const base::FilePath& dir);
  // An extension's background threw as it was registered, which each load of the extension
  // does again: it answers nothing until a load where it doesn't.
  void OnBackgroundFailed(const std::string& id);
  void Uninstall(const std::string& id);
  // Turning on one whose update wants more than the user agreed to asks first.
  void SetEnabled(const std::string& id, bool on);
  void SetUserScripts(const std::string& id, bool on);
  void CheckUpdates();
  std::string List();
  // activeTab: a press on something of the extension's lets it see the tab, and act in it.
  void Press(const std::string& id, int64_t tab);
  bool SeesPressedTab(const std::string& id, int64_t tab, const GURL& url);
  void DispatchEvent(const std::string& id,
                     const std::string& event,
                     const std::string& args_json,
                     int64_t pressed);
  void OpenPopup(int64_t window,
                 const std::string& id,
                 const GURL& url,
                 const gfx::RectF& anchor);
  void ClosePopup();
  void ChoosePath(int64_t window, int kind);
  // The open popup's page, or null.
  content::WebContents* popup_contents() const;
  // An extension's icon as a data: URL, or "" until it has been read.
  std::string IconOf(const std::string& id) const;

  // What //extensions' installer asks the browser for, beside the registry of
  // schemes extensions handle. Each is Chromium's own class, with nothing behind it
  // that could say no: the blocklist has no list.
  custom_handlers::ProtocolHandlerRegistry* protocol_handlers() const {
    return protocol_handlers_.get();
  }
  extensions::Blocklist* blocklist() const { return blocklist_.get(); }
  extensions::InstallTracker* install_tracker() const {
    return install_tracker_.get();
  }
  extensions::InstallStageTracker* install_stage_tracker() const {
    return install_stage_tracker_.get();
  }
  // An install from a store's page also wants these two. The verifier is never
  // started, so it verifies nothing.
  extensions::InstallVerifier* install_verifier() const {
    return install_verifier_.get();
  }
  extensions::SharedModuleService* shared_modules() const {
    return shared_modules_.get();
  }

  // The installer's question, which goes to Go. done runs with the answer. The icon
  // is read from the extension's files, unless the asker has it as a data: URL.
  void AskToInstall(
      const extensions::Extension* extension,
      const std::string& icon,
      bool from_file,
      extensions::ExtensionInstallPromptClient::DoneCallback done);
  // A store page's Remove button asks the same way: Go shows "Remove?" and done runs
  // with the answer.
  void AskToRemove(const extensions::Extension* extension,
                   base::OnceCallback<void(bool)> done);
  // What an extension's update wants beyond what the user agreed to, asked the same way.
  void AskForMore(const extensions::Extension* extension,
                  const extensions::PermissionSet& wanted,
                  extensions::ExtensionInstallPromptClient::DoneCallback done);
  void AskToAllow(const extensions::Extension* extension,
                  base::OnceCallback<void(bool)> done);
  // A prompt for an install that begins somewhere other than Install: a store's page.
  std::unique_ptr<extensions::ExtensionInstallPromptClient>
  CreateInstallPrompt();

 private:
  // What an extension shows in our UI that takes reading files: its icons, as data: URLs.
  struct Icons {
    std::string icon;
    std::string action_icon;
  };

  void LoadInstalled();
  void Add(scoped_refptr<const extensions::Extension> extension);
  // What an extension asks for that it wasn't granted, as NewPermissions lists it.
  std::vector<std::string> NotGranted(const extensions::Extension* extension);
  void OnStoreDownloaded(const std::string& id, base::FilePath file);
  void OnPackageInstalled(
      const base::FilePath& path,
      scoped_refptr<extensions::CrxInstaller> installer,
      const std::optional<extensions::CrxInstallError>& error);
  void OnUnpackedLoaded(const base::FilePath& dir,
                        const extensions::Extension* extension,
                        const base::FilePath& path,
                        const std::u16string& error);
  void InstallDone(const base::FilePath& path,
                   const std::string& id,
                   const std::string& error,
                   bool cancelled);
  void ReadIcons(const extensions::Extension* extension);
  void OnIconsRead(const std::string& id, Icons icons);
  void OnPromptIconRead(int64_t prompt, base::DictValue details, Icons icons);
  void PathChosen(const base::FilePath& path);
  void Changed();

  // extensions::ExtensionRegistryObserver:
  void OnExtensionLoaded(content::BrowserContext* browser_context,
                         const extensions::Extension* extension) override;
  void OnExtensionUnloaded(content::BrowserContext* browser_context,
                           const extensions::Extension* extension,
                           extensions::UnloadedExtensionReason reason) override;
  void OnExtensionUninstalled(content::BrowserContext* browser_context,
                              const extensions::Extension* extension,
                              extensions::UninstallReason reason) override;
  // The observer has a notice of the same name as the registrar's question below.
  using extensions::ExtensionRegistryObserver::OnExtensionInstalled;

  // extensions::PermissionsManager::Observer:
  void OnExtensionPermissionsUpdated(
      const extensions::Extension& extension,
      const extensions::PermissionSet& permissions,
      extensions::PermissionsManager::UpdateReason reason) override;

  // extensions::ExtensionRegistrar::Delegate:
  void PreAddExtension(const extensions::Extension* extension,
                       const extensions::Extension* old_extension) override;
  void OnAddNewOrUpdatedExtension(
      const extensions::Extension* extension) override;
  void PostActivateExtension(
      scoped_refptr<const extensions::Extension> extension) override;
  void PostDeactivateExtension(
      scoped_refptr<const extensions::Extension> extension) override;
  void PreUninstallExtension(
      scoped_refptr<const extensions::Extension> extension) override;
  void PostUninstallExtension(
      scoped_refptr<const extensions::Extension> extension,
      base::OnceClosure done_callback) override;
  void LoadExtensionForReload(const extensions::ExtensionId& extension_id,
                              const base::FilePath& path) override;
  void LoadExtensionForReloadWithQuietFailure(
      const extensions::ExtensionId& extension_id,
      const base::FilePath& path) override;
  void ShowExtensionDisabledError(const extensions::Extension* extension,
                                  bool is_remote_install) override;
  bool CanEnableExtension(const extensions::Extension* extension) override;
  bool CanDisableExtension(const extensions::Extension* extension) override;
  void GrantActivePermissions(const extensions::Extension* extension) override;
  void UpdateExternalExtensionAlert() override;
  base::flat_set<int> GetDisableReasonsOnInstalled(
      const extensions::Extension* extension,
      int install_flags) override;
  void OnExtensionInstalled(const extensions::Extension* extension,
                            const syncer::StringOrdinal& page_ordinal,
                            int install_flags,
                            base::DictValue ruleset_install_prefs) override;

  const raw_ptr<content::BrowserContext> browser_context_;
  std::unique_ptr<ExtensionsBrowserClient> client_;
  std::unique_ptr<PrefService> prefs_;
  std::unique_ptr<custom_handlers::ProtocolHandlerRegistry> protocol_handlers_;
  std::unique_ptr<extensions::Blocklist> blocklist_;
  std::unique_ptr<extensions::InstallTracker> install_tracker_;
  std::unique_ptr<extensions::InstallStageTracker> install_stage_tracker_;
  std::unique_ptr<extensions::InstallVerifier> install_verifier_;
  std::unique_ptr<extensions::SharedModuleService> shared_modules_;
  std::map<std::string, Icons> icons_;
  // The loaded extensions whose background couldn't start.
  std::set<std::string> failed_;
  // The prompts Go hasn't answered yet.
  std::map<int64_t, base::OnceCallback<void(bool)>> prompts_;
  int64_t next_prompt_ = 1;
  std::unique_ptr<ExtensionPopup> popup_;
  std::unique_ptr<ExtensionUpdates> updates_;
  // The store installs fetching their package, by extension id.
  std::map<std::string, std::unique_ptr<network::SimpleURLLoader>> downloads_;
  base::WeakPtrFactory<Extensions> weak_factory_{this};
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_EXTENSIONS_BROWSER_EXTENSIONS_H_
