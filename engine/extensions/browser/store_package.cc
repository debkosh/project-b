#include "project_b/engine/extensions/browser/store_package.h"

#include "base/command_line.h"
#include "base/strings/utf_string_conversions.h"
#include "components/crx_file/crx_verifier.h"
#include "extensions/browser/install/crx_install_error.h"
#include "extensions/browser/install/sandboxed_unpacker_failure_reason.h"

namespace project_b {

namespace {

// Whether the file isn't a whole package, as when a download is cut short, rather than a
// package whose signatures don't hold.
bool IsDamaged(const extensions::CrxInstallError& error) {
  using Reason = extensions::SandboxedUnpackerFailureReason;
  if (error.type() !=
      extensions::CrxInstallErrorType::SANDBOXED_UNPACKER_FAILURE) {
    return false;
  }
  switch (error.sandbox_failure_detail()) {
    case Reason::CRX_FILE_NOT_READABLE:
    case Reason::CRX_HEADER_INVALID:
    case Reason::CRX_MAGIC_NUMBER_INVALID:
    case Reason::CRX_VERSION_NUMBER_INVALID:
    case Reason::UNZIP_FAILED:
      return true;
    default:
      return false;
  }
}

}  // namespace

bool IsStoreSignatureRequired() {
#if defined(OFFICIAL_BUILD)
  return true;
#else
  return !base::CommandLine::ForCurrentProcess()->HasSwitch(
      kUnsignedStoreSwitch);
#endif
}

crx_file::VerifierFormat StoreFormat() {
  return IsStoreSignatureRequired()
             ? crx_file::VerifierFormat::CRX3_WITH_PUBLISHER_PROOF
             : crx_file::VerifierFormat::CRX3;
}

std::string StoreInstallError(const extensions::CrxInstallError& error) {
  if (IsDamaged(error)) {
    return "The file from the store is damaged.";
  }
  if (error.IsCrxVerificationFailedError() ||
      (error.type() == extensions::CrxInstallErrorType::OTHER &&
       error.detail() == extensions::CrxInstallErrorDetail::UNEXPECTED_ID)) {
    return "It couldn't be verified as coming from the store.";
  }
  return base::UTF16ToUTF8(error.message());
}

}  // namespace project_b
