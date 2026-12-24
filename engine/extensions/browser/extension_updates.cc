#include "project_b/engine/extensions/browser/extension_updates.h"

#include <utility>

#include "base/command_line.h"
#include "base/files/file_util.h"
#include "base/functional/bind.h"
#include "base/logging.h"
#include "base/strings/escape.h"
#include "base/strings/strcat.h"
#include "base/strings/utf_string_conversions.h"
#include "base/values.h"
#include "base/version_info/version_info.h"
#include "components/update_client/update_query_params.h"
#include "content/public/browser/browser_context.h"
#include "content/public/browser/storage_partition.h"
#include "extensions/browser/crx_file_info.h"
#include "extensions/browser/crx_installer.h"
#include "extensions/browser/disable_reason.h"
#include "extensions/browser/extension_file_task_runner.h"
#include "extensions/browser/extension_prefs.h"
#include "extensions/browser/extension_registrar.h"
#include "extensions/browser/extension_registry.h"
#include "extensions/browser/install/crx_install_error.h"
#include "extensions/browser/updater/safe_manifest_parser.h"
#include "extensions/common/extension.h"
#include "extensions/common/extension_urls.h"
#include "extensions/common/manifest.h"
#include "extensions/common/manifest_handlers/manifest_url_handlers.h"
#include "extensions/common/switches.h"
#include "net/base/net_errors.h"
#include "net/traffic_annotation/network_traffic_annotation.h"
#include "project_b/engine/extensions/browser/store_package.h"
#include "services/data_decoder/public/cpp/data_decoder.h"
#include "services/data_decoder/public/cpp/safe_xml_parser.h"
#include "services/network/public/cpp/resource_request.h"
#include "services/network/public/cpp/simple_url_loader.h"

namespace project_b {

namespace {

// Where the store says which version of an extension it has: the Chrome Web Store's update
// address, or /update of the store --apps-gallery-url names.
GURL UpdateURL(const std::string& id, const std::string& version) {
  const base::CommandLine* command_line = base::CommandLine::ForCurrentProcess();
  const GURL base =
      command_line->HasSwitch(extensions::switches::kAppsGalleryURL)
          ? GURL(command_line->GetSwitchValueASCII(
                     extensions::switches::kAppsGalleryURL))
                .Resolve("/update")
          : extension_urls::GetWebstoreUpdateUrl();
  return GURL(base::StrCat(
      {base.spec(), "?response=updatecheck&",
       update_client::UpdateQueryParams::Get(
           update_client::UpdateQueryParams::CRX),
       "&x=",
       base::EscapeQueryParamValue(
           base::StrCat({"id=", id, "&v=", version, "&uc"}), true)}));
}

// Where an extension's prefs keep the store's mark.
constexpr char kStoreMark[] = "project_b_store_mark";

// The store's marks as its answer names them, the worst first.
constexpr std::pair<const char*, const char*> kMarks[] = {
    {"_malware", "malware"},
    {"_policy_violation", "policy"},
    {"_potentially_uws", "unwanted"},
};

// How bad a mark is, 0 for none.
int Weight(const std::string& mark) {
  int weight = std::size(kMarks);
  for (const auto& [attribute, name] : kMarks) {
    if (mark == name) {
      return weight;
    }
    weight--;
  }
  return 0;
}

}  // namespace

std::string StoreMark(content::BrowserContext* browser_context,
                      const std::string& id) {
  std::string mark;
  extensions::ExtensionPrefs::Get(browser_context)
      ->ReadPrefAsString(id, kStoreMark, &mark);
  return mark;
}

ExtensionUpdates::ExtensionUpdates(content::BrowserContext* browser_context,
                                   base::RepeatingClosure changed)
    : browser_context_(browser_context), changed_(std::move(changed)) {}

ExtensionUpdates::~ExtensionUpdates() = default;

void ExtensionUpdates::Check() {
  for (const auto& extension :
       extensions::ExtensionRegistry::Get(browser_context_)
           ->GenerateInstalledExtensionsSet()) {
    // One the user picked as a file is the store's too when it names the store as where its
    // updates come from.
    if ((extension->from_webstore() ||
         extensions::ManifestURL::UpdatesFromGallery(extension.get())) &&
        !extensions::Manifest::IsUnpackedLocation(extension->location()) &&
        !busy_.count(extension->id())) {
      Ask(extension->id(), extension->VersionString());
    }
  }
}

std::unique_ptr<network::SimpleURLLoader> ExtensionUpdates::Load(
    const GURL& url) {
  net::NetworkTrafficAnnotationTag annotation =
      net::DefineNetworkTrafficAnnotation("project_b_extension_update", R"(
        semantics {
          sender: "Project B extension updates"
          description: "Asks the store for a newer version of an installed extension, and fetches it."
          trigger: "Soon after a start, then every few hours, while an extension from the store is installed."
          data: "The extension's id and version, and the browser's version."
          destination: GOOGLE_OWNED_SERVICE
        }
        policy {
          cookies_allowed: NO
          setting: "Settings, Flags, Extensions turns extensions off."
        })");
  auto request = std::make_unique<network::ResourceRequest>();
  request->url = url;
  request->credentials_mode = network::mojom::CredentialsMode::kOmit;
  return network::SimpleURLLoader::Create(std::move(request), annotation);
}

void ExtensionUpdates::Ask(const std::string& id, const std::string& version) {
  auto& loader = busy_[id] = Load(UpdateURL(id, version));
  loader->DownloadToString(
      browser_context_->GetDefaultStoragePartition()
          ->GetURLLoaderFactoryForBrowserProcess()
          .get(),
      base::BindOnce(&ExtensionUpdates::OnAnswer, weak_factory_.GetWeakPtr(),
                     id),
      64 * 1024);
}

void ExtensionUpdates::OnAnswer(const std::string& id,
                                std::optional<std::string> xml) {
  if (!xml) {
    LOG(WARNING) << "extension updates: the store didn't answer for " << id
                 << ": " << net::ErrorToShortString(busy_[id]->NetError());
    busy_.erase(id);
    return;
  }
  busy_[id].reset();
  data_decoder::DataDecoder::ParseXmlIsolated(
      *xml, data_decoder::mojom::XmlParser::WhitespaceBehavior::kIgnore,
      base::BindOnce(&ExtensionUpdates::OnMarkRead, weak_factory_.GetWeakPtr(),
                     id));
  extensions::ParseUpdateManifest(
      *xml, base::BindOnce(&ExtensionUpdates::OnParsed,
                           weak_factory_.GetWeakPtr(), id));
}

// //extensions' own reader of the answer drops the store's marks. One newly marked, or marked
// worse, is turned off with its data kept, for the reason Chromium gives its grey list. The
// mark is kept, so one the person turned on again stays on. A mark taken back brings it on
// again when nothing else keeps it off.
void ExtensionUpdates::OnMarkRead(
    const std::string& id,
    base::expected<base::Value, std::string> answer) {
  if (!answer.has_value() ||
      !extensions::ExtensionRegistry::Get(browser_context_)
           ->GetInstalledExtension(id)) {
    return;
  }
  const base::Value* app =
      data_decoder::GetXmlElementChildWithTag(*answer, "app");
  const base::Value* check =
      app && data_decoder::GetXmlElementAttribute(*app, "appid") == id
          ? data_decoder::GetXmlElementChildWithTag(*app, "updatecheck")
          : nullptr;
  if (!check) {
    return;
  }
  std::string mark;
  for (const auto& [attribute, name] : kMarks) {
    if (data_decoder::GetXmlElementAttribute(*check, attribute) == "true") {
      mark = name;
      break;
    }
  }
  const std::string had = StoreMark(browser_context_, id);
  if (mark == had) {
    return;
  }
  extensions::ExtensionPrefs::Get(browser_context_)
      ->UpdateExtensionPref(
          id, kStoreMark,
          mark.empty() ? std::nullopt : std::make_optional(base::Value(mark)));
  auto* registrar = extensions::ExtensionRegistrar::Get(browser_context_);
  if (mark.empty()) {
    registrar->RemoveDisableReasonAndMaybeEnable(
        id, extensions::disable_reason::DISABLE_GREYLIST);
  } else if (Weight(mark) > Weight(had)) {
    LOG(WARNING) << "extensions: the store marks " << id << " as " << mark
                 << "; it is turned off";
    registrar->DisableExtension(
        id, {extensions::disable_reason::DISABLE_GREYLIST});
  }
  changed_.Run();
}

void ExtensionUpdates::OnParsed(
    const std::string& id,
    std::unique_ptr<extensions::UpdateManifestResults> results,
    const std::optional<extensions::ManifestParseFailure>& failure) {
  const extensions::Extension* extension =
      extensions::ExtensionRegistry::Get(browser_context_)
          ->GetInstalledExtension(id);
  if (results && extension) {
    for (const extensions::UpdateManifestResult& result :
         results->update_list) {
      const base::Version version(result.version);
      const base::Version needs(result.browser_min_version);
      if (result.extension_id != id || result.parse_error ||
          !result.crx_url.is_valid() || !version.IsValid() ||
          version <= extension->version() ||
          (needs.IsValid() && needs > version_info::GetVersion())) {
        continue;
      }
      auto& loader = busy_[id] = Load(result.crx_url);
      loader->DownloadToTempFile(
          browser_context_->GetDefaultStoragePartition()
              ->GetURLLoaderFactoryForBrowserProcess()
              .get(),
          base::BindOnce(&ExtensionUpdates::OnDownloaded,
                         weak_factory_.GetWeakPtr(), id, version,
                         result.package_hash));
      return;
    }
  }
  if (failure) {
    LOG(WARNING) << "extension updates: the store's answer for " << id
                 << " can't be read: " << failure->error_detail;
  }
  busy_.erase(id);
}

// The package is held to the id, the version and the hash the store named, and to the store's
// signature. One that fails leaves the version installed as it is. It is given no
// permission here: Extensions::PreAddExtension grants what needs no asking, and turns the
// extension off when the rest is the user's to agree to.
void ExtensionUpdates::OnDownloaded(const std::string& id,
                                    const base::Version& version,
                                    const std::string& hash,
                                    base::FilePath file) {
  const extensions::Extension* extension =
      extensions::ExtensionRegistry::Get(browser_context_)
          ->GetInstalledExtension(id);
  if (file.empty() || !extension) {
    if (file.empty()) {
      LOG(WARNING) << "extension updates: " << id << " " << version
                   << " didn't download: "
                   << net::ErrorToShortString(busy_[id]->NetError());
    } else {
      extensions::GetExtensionFileTaskRunner()->PostTask(
          FROM_HERE, base::GetDeleteFileCallback(file));
    }
    busy_.erase(id);
    return;
  }
  busy_[id].reset();
  scoped_refptr<extensions::CrxInstaller> installer =
      extensions::CrxInstaller::CreateSilent(browser_context_);
  installer->set_is_update(true);
  installer->set_expected_id(id);
  installer->set_expected_version(version, /*fail_install_if_unexpected=*/true);
  installer->set_install_source(extension->location());
  installer->InitializeCreationFlagsForUpdate(extension,
                                              extensions::Extension::NO_FLAGS);
  installer->set_delete_source(true);
  installer->set_install_immediately(true);
  installer->AddInstallerCallback(
      base::BindOnce(&ExtensionUpdates::OnInstalled, weak_factory_.GetWeakPtr(),
                     id, extension->path()));
  extensions::CRXFileInfo package(file, StoreFormat());
  package.expected_hash = hash;
  installer->InstallCrxFile(package);
}

// The version before is no longer in use, so its folder goes.
void ExtensionUpdates::OnInstalled(
    const std::string& id,
    const base::FilePath& old_path,
    const std::optional<extensions::CrxInstallError>& error) {
  busy_.erase(id);
  if (error) {
    LOG(WARNING) << "extension updates: " << id
                 << " didn't install, and the version before stays: "
                 << base::UTF16ToUTF8(error->message());
    return;
  }
  const extensions::Extension* extension =
      extensions::ExtensionRegistry::Get(browser_context_)
          ->GetInstalledExtension(id);
  if (extension && extension->path() != old_path) {
    extensions::GetExtensionFileTaskRunner()->PostTask(
        FROM_HERE, base::GetDeletePathRecursivelyCallback(old_path));
  }
}

}  // namespace project_b
