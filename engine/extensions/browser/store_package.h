#ifndef PROJECT_B_ENGINE_EXTENSIONS_BROWSER_STORE_PACKAGE_H_
#define PROJECT_B_ENGINE_EXTENSIONS_BROWSER_STORE_PACKAGE_H_

#include <string>

namespace crx_file {
enum class VerifierFormat;
}

namespace extensions {
class CrxInstallError;
}

namespace project_b {

// A package from the store, by its page, by id or as an update, must carry the store's own
// signature beside its developer's (docs/extensions.md, "The store's signature"). Only the
// store's key makes one, so a test's store, whose packages have none, needs this switch.
// Nothing in the app passes it, an official build (the published Mac app) ignores it, and any
// other says in the log that it is on.
inline constexpr char kUnsignedStoreSwitch[] = "pb-unsigned-store";

bool IsStoreSignatureRequired();

// What CrxInstaller holds a package from the store to.
crx_file::VerifierFormat StoreFormat();

// Why a package from the store wasn't installed, for the person, as a sentence.
std::string StoreInstallError(const extensions::CrxInstallError& error);

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_EXTENSIONS_BROWSER_STORE_PACKAGE_H_
