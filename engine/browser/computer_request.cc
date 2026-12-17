#include "project_b/engine/browser/computer_request.h"

#include <algorithm>
#include <array>
#include <optional>
#include <utility>

#include "base/base64url.h"
#include "base/functional/bind.h"
#include "base/json/json_reader.h"
#include "components/cbor/values.h"
#include "components/cbor/writer.h"
#include "crypto/random.h"
#include "device/fido/cable/v2_handshake.h"
#include "device/fido/public/fido_constants.h"

namespace project_b {

namespace cable = device::cablev2::authenticator;
using Code = device::CtapDeviceResponseCode;

namespace {

std::string Encode(base::span<const uint8_t> bytes) {
  return base::Base64UrlEncode(bytes, base::Base64UrlEncodePolicy::OMIT_PADDING);
}

std::optional<std::vector<uint8_t>> Decode(const base::DictValue& dict, const char* key) {
  const std::string* text = dict.FindString(key);
  return text ? base::Base64UrlDecode(*text, base::Base64UrlDecodePolicy::IGNORE_PADDING)
              : std::nullopt;
}

base::ListValue Ids(const std::vector<device::PublicKeyCredentialDescriptor>& credentials) {
  base::ListValue out;
  for (const auto& credential : credentials) {
    out.Append(Encode(credential.id));
  }
  return out;
}

// A CTAP answer: that it went well, then the map.
std::vector<uint8_t> Success(cbor::Value::MapValue map) {
  std::vector<uint8_t> out = *cbor::Writer::Write(cbor::Value(std::move(map)));
  out.insert(out.begin(), static_cast<uint8_t>(Code::kSuccess));
  return out;
}

}  // namespace

// The phone, as Chromium's code asks it: it owns this, and may hold it after the request
// it belongs to has gone.
class ComputerRequest::Phone : public cable::Platform {
 public:
  explicit Phone(base::WeakPtr<ComputerRequest> request) : request_(std::move(request)) {}

  void MakeCredential(device::CtapMakeCredentialRequest request, CTAPCallback reply) override {
    if (request_) {
      request_->Make(std::move(request), std::move(reply));
    }
  }
  void GetAssertion(device::CtapGetAssertionRequest request, CTAPCallback reply) override {
    if (request_) {
      request_->Sign(std::move(request), std::move(reply));
    }
  }
  void OnStatus(Status status) override {}
  void OnCompleted(std::optional<Error> error) override {
    if (request_) {
      request_->Ended(error == Error::TUNNEL_SERVER_CONNECT_FAILED ? "offline" : "away");
    }
  }
  std::unique_ptr<BLEAdvert> SendBLEAdvert(
      base::span<const uint8_t, device::cablev2::kAdvertSize> payload) override {
    return request_ ? request_->advert_.Run(payload) : nullptr;
  }

 private:
  base::WeakPtr<ComputerRequest> request_;
};

ComputerRequest::ComputerRequest(StepCallback step, AdvertCallback advert)
    : step_(std::move(step)), advert_(std::move(advert)) {}

ComputerRequest::~ComputerRequest() = default;

void ComputerRequest::Start(const std::string& code, device::NetworkContextFactory network) {
  std::optional<device::cablev2::qr::Components> qr = device::cablev2::qr::Parse(code);
  if (!qr) {
    Ended("away");
    return;
  }
  // The secret a phone makes a lasting link to a computer with. We make none, so it is new
  // each time and nothing is kept.
  std::array<uint8_t, device::cablev2::kRootSecretSize> secret;
  crypto::RandBytes(secret);
  transaction_ = cable::TransactFromQRCode(
      std::make_unique<Phone>(weak_factory_.GetWeakPtr()), std::move(network), secret, "Project B",
      qr->secret, qr->peer_identity, std::nullopt);
}

void ComputerRequest::Make(device::CtapMakeCredentialRequest request, Reply reply) {
  reply_ = std::move(reply);
  create_ = true;
  // ES256 alone, the key Go makes. A site that takes none is told no: at "unsupported" the
  // computer asks for a touch, as of a security key, and waits for it.
  if (!std::ranges::contains(
          request.public_key_credential_params.public_key_credential_params(),
          static_cast<int32_t>(device::CoseAlgorithmIdentifier::kEs256),
          &device::PublicKeyCredentialParams::CredentialInfo::algorithm)) {
    Refuse(Code::kCtap2ErrOperationDenied);
    Ended("away");
    return;
  }
  base::DictValue user;
  user.Set("id", Encode(request.user.id));
  user.Set("name", request.user.name.value_or(std::string()));
  user.Set("displayName", request.user.display_name.value_or(std::string()));
  own_ = base::DictValue();
  own_.Set("user", std::move(user));
  own_.Set("exclude", Ids(request.exclude_list));
  base::DictValue key;
  key.Set("request", "create");
  key.Set("site", request.rp.id);
  key.Set("phone", false);
  key.Set("own", true);
  key.Set("only", true);
  step_.Run("key", std::move(key));
}

void ComputerRequest::Sign(device::CtapGetAssertionRequest request, Reply reply) {
  reply_ = std::move(reply);
  create_ = false;
  named_ = !request.allow_list.empty();
  own_ = base::DictValue();
  own_.Set("clientDataHash", Encode(request.client_data_hash));
  base::DictValue key;
  key.Set("request", "get");
  key.Set("site", request.rp_id);
  key.Set("phone", false);
  key.Set("own", true);
  key.Set("only", true);
  key.Set("allow", Ids(request.allow_list));
  step_.Run("key", std::move(key));
}

void ComputerRequest::Ended(const std::string& reason) {
  if (ended_) {
    return;
  }
  ended_ = true;
  reply_.Reset();
  base::DictValue carries;
  carries.Set("reason", reason);
  step_.Run("computerEnded", std::move(carries));
}

void ComputerRequest::Refuse(Code code) {
  if (reply_) {
    std::move(reply_).Run({static_cast<uint8_t>(code)});
  }
}

void ComputerRequest::Answer(const std::string& action, const std::string& text) {
  if (action == "own") {
    if (reply_) {
      step_.Run(create_ ? "ownMake" : "ownSign", own_.Clone());
    }
  } else if (action == "made") {
    Made(text);
  } else if (action == "signed") {
    Signed(text);
  } else if (action == "ownFailed") {
    // Chromium's code answers a site that named no passkey nothing at all when there is none
    // here, and the computer would wait: that site hears no instead.
    Refuse(text == "excluded"          ? Code::kCtap2ErrCredentialExcluded
           : text == "none" && named_ ? Code::kCtap2ErrNoCredentials
                                       : Code::kCtap2ErrOperationDenied);
  } else if (action == "cancel") {
    // A computer that asked hears no, over the connection, which it then closes. One that
    // hasn't yet, or isn't there, finds it closed.
    if (reply_) {
      Refuse(Code::kCtap2ErrOperationDenied);
    } else {
      transaction_.reset();
    }
  }
}

void ComputerRequest::Made(const std::string& text) {
  if (!reply_) {
    return;
  }
  std::optional<base::DictValue> made = base::JSONReader::ReadDict(text, base::JSON_PARSE_RFC);
  std::optional<std::vector<uint8_t>> data;
  if (!made || !(data = Decode(*made, "authData"))) {
    Refuse(Code::kCtap2ErrOther);
    return;
  }
  cbor::Value::MapValue map;
  map.emplace(1, "none");
  map.emplace(2, std::move(*data));
  map.emplace(3, cbor::Value::MapValue());
  std::move(reply_).Run(Success(std::move(map)));
}

void ComputerRequest::Signed(const std::string& text) {
  if (!reply_) {
    return;
  }
  std::optional<base::DictValue> got = base::JSONReader::ReadDict(text, base::JSON_PARSE_RFC);
  std::optional<std::vector<uint8_t>> id, data, signature, user;
  if (!got || !(id = Decode(*got, "credentialId")) || !(data = Decode(*got, "authData")) ||
      !(signature = Decode(*got, "signature")) || !(user = Decode(*got, "userHandle"))) {
    Refuse(Code::kCtap2ErrOther);
    return;
  }
  cbor::Value::MapValue credential;
  credential.emplace("id", std::move(*id));
  credential.emplace("type", "public-key");
  cbor::Value::MapValue account;
  account.emplace("id", std::move(*user));
  cbor::Value::MapValue map;
  map.emplace(1, std::move(credential));
  map.emplace(2, std::move(*data));
  map.emplace(3, std::move(*signature));
  map.emplace(4, std::move(account));
  if (!named_) {
    // The person chose the account here, so the computer asks for none.
    map.emplace(6, true);
  }
  std::move(reply_).Run(Success(std::move(map)));
}

}  // namespace project_b
