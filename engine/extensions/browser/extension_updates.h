#ifndef PROJECT_B_ENGINE_EXTENSIONS_BROWSER_EXTENSION_UPDATES_H_
#define PROJECT_B_ENGINE_EXTENSIONS_BROWSER_EXTENSION_UPDATES_H_

#include <map>
#include <memory>
#include <optional>
#include <string>

#include "base/files/file_path.h"
#include "base/functional/callback.h"
#include "base/memory/raw_ptr.h"
#include "base/memory/weak_ptr.h"
#include "base/types/expected.h"
#include "base/values.h"
#include "base/version.h"
#include "url/gurl.h"

namespace content {
class BrowserContext;
}

namespace extensions {
class CrxInstallError;
struct ManifestParseFailure;
struct UpdateManifestResults;
}  // namespace extensions

namespace network {
class SimpleURLLoader;
}

namespace project_b {

// Why the store took an extension down, or warns of it: "malware", "policy" or "unwanted", or
// "" for one it says nothing against. Kept in the profile, from the store's last answer.
std::string StoreMark(content::BrowserContext* browser_context,
                      const std::string& id);

// Brings the extensions that came from the store up to date, when Go says it is time
// (docs/extensions.md, "Updates"). Each is asked about and installed on its own, so one that
// fails holds up no other, and is tried again at the next check. Only the store is asked,
// never an address an extension's manifest names.
class ExtensionUpdates {
 public:
  // changed runs when the store's mark on an extension has changed.
  ExtensionUpdates(content::BrowserContext* browser_context,
                   base::RepeatingClosure changed);
  ExtensionUpdates(const ExtensionUpdates&) = delete;
  ExtensionUpdates& operator=(const ExtensionUpdates&) = delete;
  ~ExtensionUpdates();

  void Check();

 private:
  void Ask(const std::string& id, const std::string& version);
  std::unique_ptr<network::SimpleURLLoader> Load(const GURL& url);
  void OnAnswer(const std::string& id, std::optional<std::string> xml);
  // The store's mark on the extension, in the same answer.
  void OnMarkRead(const std::string& id,
                  base::expected<base::Value, std::string> answer);
  void OnParsed(const std::string& id,
                std::unique_ptr<extensions::UpdateManifestResults> results,
                const std::optional<extensions::ManifestParseFailure>& failure);
  void OnDownloaded(const std::string& id,
                    const base::Version& version,
                    const std::string& hash,
                    base::FilePath file);
  void OnInstalled(const std::string& id,
                   const base::FilePath& old_path,
                   const std::optional<extensions::CrxInstallError>& error);

  const raw_ptr<content::BrowserContext> browser_context_;
  const base::RepeatingClosure changed_;
  // The extensions being brought up to date, by id, with what is loading for each, if
  // anything is.
  std::map<std::string, std::unique_ptr<network::SimpleURLLoader>> busy_;
  base::WeakPtrFactory<ExtensionUpdates> weak_factory_{this};
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_EXTENSIONS_BROWSER_EXTENSION_UPDATES_H_
