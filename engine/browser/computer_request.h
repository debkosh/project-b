#ifndef PROJECT_B_ENGINE_BROWSER_COMPUTER_REQUEST_H_
#define PROJECT_B_ENGINE_BROWSER_COMPUTER_REQUEST_H_

#include <cstdint>
#include <memory>
#include <string>
#include <vector>

#include "base/containers/span.h"
#include "base/functional/callback.h"
#include "base/memory/weak_ptr.h"
#include "base/values.h"
#include "device/fido/cable/v2_authenticator.h"
#include "device/fido/cable/v2_constants.h"
#include "device/fido/ctap_get_assertion_request.h"
#include "device/fido/ctap_make_credential_request.h"
#include "device/fido/network_context_factory.h"

namespace project_b {

// A computer's request for one of our passkeys, from the QR code its browser shows
// (docs/passkeys.md, A computer's QR code, scanned on Android). Chromium's own code, the
// phone's side of device/fido/cable, meets the computer and carries its CTAP requests; this
// hands each to Go as the steps of a page's request ours can answer, and Go's answer back.
// The keys are Go's. Built for Android alone, and its test.
class ComputerRequest {
 public:
  // Tells Go of a step: its name, and what it carries.
  using StepCallback =
      base::RepeatingCallback<void(const std::string& name, base::DictValue carries)>;
  using Advert = device::cablev2::authenticator::Platform::BLEAdvert;
  // Sends the Bluetooth signal that only a computer close by hears, until the result goes.
  using AdvertCallback = base::RepeatingCallback<std::unique_ptr<Advert>(
      base::span<const uint8_t, device::cablev2::kAdvertSize>)>;

  ComputerRequest(StepCallback step, AdvertCallback advert);
  ComputerRequest(const ComputerRequest&) = delete;
  ComputerRequest& operator=(const ComputerRequest&) = delete;
  ~ComputerRequest();

  // Looks for the computer whose code was read, over network.
  void Start(const std::string& code, device::NetworkContextFactory network);
  // Go's answer_passkey: own, made, signed, ownFailed or cancel.
  void Answer(const std::string& action, const std::string& text);

 private:
  class Phone;
  using Reply = device::cablev2::authenticator::Platform::CTAPCallback;

  void Make(device::CtapMakeCredentialRequest request, Reply reply);
  void Sign(device::CtapGetAssertionRequest request, Reply reply);
  void Ended(const std::string& reason);
  void Made(const std::string& text);
  void Signed(const std::string& text);
  // Answers the computer with a CTAP error.
  void Refuse(device::CtapDeviceResponseCode code);

  StepCallback step_;
  AdvertCallback advert_;
  // What the computer asked and waits on, and what our making or signing step carries.
  Reply reply_;
  bool create_ = false;
  base::DictValue own_;
  // Whether the site named the passkeys it takes, so the computer isn't to hear that the
  // person chose one.
  bool named_ = false;
  // Told once: the computer closing the connection after an end is no second one.
  bool ended_ = false;
  std::unique_ptr<device::cablev2::authenticator::Transaction> transaction_;
  base::WeakPtrFactory<ComputerRequest> weak_factory_{this};
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_COMPUTER_REQUEST_H_
