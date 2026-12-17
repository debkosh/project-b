// A computer's request for our passkeys (computer_request.h), in one process: our phone's side
// against Chromium's own computer's side, the request handlers content uses for a page, with
// the relay and the Bluetooth of Chromium's tests between them. Go is played here: it hears
// the steps and answers them. The bytes of an answer are Go's own, checked in core/passkeys;
// here it is enough that the computer takes them.
// Build and run on the Mac: ninja -C out/pb project_b/engine:computer_request_test, then
// out/pb/computer_request_test.

#include "project_b/engine/browser/computer_request.h"

#include <array>
#include <memory>
#include <optional>
#include <string>
#include <utility>
#include <vector>

#include "base/base64url.h"
#include "base/containers/span.h"
#include "base/containers/to_array.h"
#include "base/functional/bind.h"
#include "base/json/json_writer.h"
#include "base/test/bind.h"
#include "base/test/launcher/unit_test_launcher.h"
#include "base/test/task_environment.h"
#include "base/test/test_suite.h"
#include "crypto/random.h"
#include "crypto/sha2.h"
#include "device/bluetooth/bluetooth_adapter_factory.h"
#include "device/fido/cable/cable_mock_bluetooth_adapter.h"
#include "device/fido/cable/v2_handshake.h"
#include "device/fido/cable/v2_test_util.h"
#include "device/fido/fido_discovery_factory.h"
#include "device/fido/fido_test_data.h"
#include "device/fido/get_assertion_request_handler.h"
#include "device/fido/make_credential_request_handler.h"
#include "mojo/core/embedder/embedder.h"
#include "services/network/public/mojom/network_context.mojom.h"
#include "services/network/test/test_network_context.h"
#include "testing/gtest/include/gtest/gtest.h"

namespace project_b {
namespace {

constexpr char kSite[] = "example.com";
constexpr char kClientData[] = "{\"type\":\"webauthn\"}";

std::string Encode(base::span<const uint8_t> bytes) {
  return base::Base64UrlEncode(bytes, base::Base64UrlEncodePolicy::OMIT_PADDING);
}

std::vector<uint8_t> Id(uint8_t fill) {
  return std::vector<uint8_t>(16, fill);
}

// What Go answers made with: the person present and checked, then the new passkey.
std::string MadeAnswer() {
  std::string data = crypto::SHA256HashString(kSite);
  data.push_back(0x45);
  data.append(4 + 16, '\0');  // The count and the maker, which ours leaves empty.
  data.append({'\0', 16});
  data.append(16, '\x07');
  data.append(std::begin(device::test_data::kTestECPublicKeyCOSE),
              std::end(device::test_data::kTestECPublicKeyCOSE));
  base::DictValue made;
  made.Set("authData", Encode(base::as_byte_span(data)));
  return *base::WriteJson(made);
}

std::string SignedAnswer(uint8_t fill) {
  std::string data = crypto::SHA256HashString(kSite);
  data.push_back(0x05);
  data.append(4, '\0');
  base::DictValue got;
  got.Set("credentialId", Encode(Id(fill)));
  got.Set("authData", Encode(base::as_byte_span(data)));
  got.Set("signature", Encode(Id(9)));
  got.Set("userHandle", Encode(Id(8)));
  return *base::WriteJson(got);
}

class ComputerRequestTest : public ::testing::Test {
 public:
  void SetUp() override {
    crypto::RandBytes(key_);
    relay_ = device::cablev2::NewMockTunnelServer(std::nullopt);
    bluetooth_ = device::cablev2::CableMockBluetoothAdapter::MakePoweredOn();
    device::BluetoothAdapterFactory::SetAdapterForTesting(bluetooth_);
    phone_ = std::make_unique<ComputerRequest>(
        base::BindLambdaForTesting([this](const std::string& name, base::DictValue carries) {
          steps_.push_back(name);
          carried_ = std::move(carries);
        }),
        base::BindLambdaForTesting(
            [this](base::span<const uint8_t, device::cablev2::kAdvertSize> payload)
                -> std::unique_ptr<ComputerRequest::Advert> {
              // Heard a moment later, as a real one is.
              base::SequencedTaskRunner::GetCurrentDefault()->PostTask(
                  FROM_HERE, base::BindOnce(
                                 [](scoped_refptr<device::cablev2::CableMockBluetoothAdapter> to,
                                    std::array<uint8_t, device::cablev2::kAdvertSize> advert) {
                                   to->AddNewTestBluetoothDevice(advert);
                                 },
                                 bluetooth_, base::ToArray(payload)));
              return std::make_unique<ComputerRequest::Advert>();
            }));
  }

  void TearDown() override {
    get_.reset();
    make_.reset();
    phone_.reset();
    // Chromium's side keeps a connection for a while after its request.
    environment_.FastForwardBy(base::Minutes(10));
  }

 protected:
  using FidoRequestType = device::FidoRequestType;

  // The computer's browser asks, and the phone reads its code.
  void ShowCode(FidoRequestType type) {
    bluetooth_->ExpectDiscoveryWithScanCallback();
    factory_.set_cable_data(type, key_, Network());
  }
  void ComputerSignsIn(std::vector<std::vector<uint8_t>> allow) {
    ShowCode(FidoRequestType::kGetAssertion);
    device::CtapGetAssertionRequest request(kSite, kClientData);
    for (auto& id : allow) {
      request.allow_list.emplace_back(device::CredentialType::kPublicKey, std::move(id));
    }
    request.user_verification = device::UserVerificationRequirement::kRequired;
    get_ = std::make_unique<device::GetAssertionRequestHandler>(
        &factory_, std::vector<std::unique_ptr<device::FidoDiscoveryBase>>(),
        device::FidoTransportProtocolSet{device::FidoTransportProtocol::kHybrid},
        std::move(request), device::CtapGetAssertionOptions(),
        /*allow_skipping_pin_touch=*/false,
        base::BindLambdaForTesting(
            [this](device::GetAssertionStatus status,
                   std::optional<std::vector<device::AuthenticatorGetAssertionResponse>> got,
                   device::FidoAuthenticator*) {
              signed_status_ = status;
              signed_ = std::move(got);
            }));
    Scan(FidoRequestType::kGetAssertion);
  }
  void ComputerMakes(int32_t algorithm) {
    ShowCode(FidoRequestType::kMakeCredential);
    device::PublicKeyCredentialUserEntity user(Id(8));
    user.name = "asha@example.com";
    user.display_name = "Asha Rao";
    device::CtapMakeCredentialRequest request(
        kClientData, device::PublicKeyCredentialRpEntity(kSite), std::move(user),
        device::PublicKeyCredentialParams({{device::CredentialType::kPublicKey, algorithm}}));
    request.exclude_list.emplace_back(device::CredentialType::kPublicKey, Id(3));
    device::MakeCredentialOptions options;
    options.resident_key = device::ResidentKeyRequirement::kRequired;
    options.user_verification = device::UserVerificationRequirement::kRequired;
    make_ = std::make_unique<device::MakeCredentialRequestHandler>(
        &factory_, std::vector<std::unique_ptr<device::FidoDiscoveryBase>>(),
        device::FidoTransportProtocolSet{device::FidoTransportProtocol::kHybrid},
        std::move(request), options,
        base::BindLambdaForTesting(
            [this](device::MakeCredentialStatus status,
                   std::optional<device::AuthenticatorMakeCredentialResponse> made,
                   const device::FidoAuthenticator*) {
              made_status_ = status;
              made_ = std::move(made);
            }));
    Scan(FidoRequestType::kMakeCredential);
  }
  void Scan(FidoRequestType type) {
    phone_->Start(device::cablev2::qr::Encode(key_, type), Network());
    environment_.FastForwardBy(base::Seconds(5));
  }
  void Answer(const std::string& action, const std::string& text = std::string()) {
    phone_->Answer(action, text);
    environment_.FastForwardBy(base::Seconds(5));
  }
  std::string Carried(const char* key) {
    const std::string* text = carried_.FindString(key);
    return text ? *text : std::string();
  }
  device::NetworkContextFactory Network() {
    return base::BindLambdaForTesting(
        [this]() -> network::mojom::NetworkContext* { return relay_.get(); });
  }

  base::test::TaskEnvironment environment_{base::test::TaskEnvironment::TimeSource::MOCK_TIME};
  std::array<uint8_t, device::cablev2::kQRKeySize> key_;
  std::unique_ptr<network::mojom::NetworkContext> relay_;
  scoped_refptr<device::cablev2::CableMockBluetoothAdapter> bluetooth_;
  device::FidoDiscoveryFactory factory_;
  std::unique_ptr<device::GetAssertionRequestHandler> get_;
  std::unique_ptr<device::MakeCredentialRequestHandler> make_;
  std::unique_ptr<ComputerRequest> phone_;

  std::vector<std::string> steps_;
  base::DictValue carried_;
  std::optional<device::GetAssertionStatus> signed_status_;
  std::optional<std::vector<device::AuthenticatorGetAssertionResponse>> signed_;
  std::optional<device::MakeCredentialStatus> made_status_;
  std::optional<device::AuthenticatorMakeCredentialResponse> made_;
};

using Steps = std::vector<std::string>;

TEST_F(ComputerRequestTest, SignsIn) {
  ComputerSignsIn({});
  ASSERT_EQ(steps_, Steps{"key"});
  EXPECT_EQ(Carried("request"), "get");
  EXPECT_EQ(Carried("site"), kSite);
  EXPECT_TRUE(carried_.FindList("allow")->empty());
  EXPECT_FALSE(signed_status_);

  Answer("own");
  ASSERT_EQ(steps_, (Steps{"key", "ownSign"}));
  EXPECT_EQ(Carried("clientDataHash"), Encode(crypto::SHA256Hash(base::as_byte_span(
                                           std::string(kClientData)))));
  Answer("signed", SignedAnswer(5));
  ASSERT_EQ(signed_status_, device::GetAssertionStatus::kSuccess);
  ASSERT_EQ(signed_->size(), 1u);
  const auto& got = signed_->at(0);
  EXPECT_EQ(got.credential->id, Id(5));
  EXPECT_EQ(got.signature, Id(9));
  EXPECT_EQ(got.user_entity->id, Id(8));
  // Chosen on the phone: the computer asks for no account.
  EXPECT_TRUE(got.user_selected);
}

// A site that names the passkeys it takes, after a username was typed.
TEST_F(ComputerRequestTest, SignsInByName) {
  ComputerSignsIn({Id(4), Id(5)});
  ASSERT_EQ(steps_, Steps{"key"});
  const base::ListValue* allow = carried_.FindList("allow");
  ASSERT_EQ(allow->size(), 2u);
  EXPECT_EQ((*allow)[1].GetString(), Encode(Id(5)));
  Answer("own");
  Answer("signed", SignedAnswer(5));
  ASSERT_EQ(signed_status_, device::GetAssertionStatus::kSuccess);
  EXPECT_EQ(signed_->at(0).credential->id, Id(5));
}

TEST_F(ComputerRequestTest, Makes) {
  ComputerMakes(static_cast<int32_t>(device::CoseAlgorithmIdentifier::kEs256));
  ASSERT_EQ(steps_, Steps{"key"});
  EXPECT_EQ(Carried("request"), "create");
  EXPECT_EQ(Carried("site"), kSite);
  Answer("own");
  ASSERT_EQ(steps_, (Steps{"key", "ownMake"}));
  const base::DictValue* user = carried_.FindDict("user");
  EXPECT_EQ(*user->FindString("id"), Encode(Id(8)));
  EXPECT_EQ(*user->FindString("name"), "asha@example.com");
  EXPECT_EQ(*user->FindString("displayName"), "Asha Rao");
  ASSERT_EQ(carried_.FindList("exclude")->size(), 1u);
  EXPECT_EQ((*carried_.FindList("exclude"))[0].GetString(), Encode(Id(3)));
  Answer("made", MadeAnswer());
  ASSERT_EQ(made_status_, device::MakeCredentialStatus::kSuccess);
  EXPECT_EQ(made_->attestation_object.GetCredentialId(), Id(7));
}

// The computer hears at once that it can't have what it asked, and why where it may.
TEST_F(ComputerRequestTest, SavedAlready) {
  ComputerMakes(static_cast<int32_t>(device::CoseAlgorithmIdentifier::kEs256));
  Answer("ownFailed", "excluded");
  EXPECT_EQ(made_status_, device::MakeCredentialStatus::kUserConsentButCredentialExcluded);
}

TEST_F(ComputerRequestTest, NoneHereByName) {
  ComputerSignsIn({Id(4)});
  Answer("ownFailed", "none");
  EXPECT_EQ(signed_status_, device::GetAssertionStatus::kUserConsentButCredentialNotRecognized);
}

TEST_F(ComputerRequestTest, NoneHere) {
  ComputerSignsIn({});
  Answer("ownFailed", "none");
  EXPECT_EQ(signed_status_, device::GetAssertionStatus::kUserConsentDenied);
}

TEST_F(ComputerRequestTest, Cancelled) {
  ComputerSignsIn({});
  Answer("cancel");
  EXPECT_EQ(signed_status_, device::GetAssertionStatus::kUserConsentDenied);
}

TEST_F(ComputerRequestTest, AKeyWeDontMake) {
  ComputerMakes(static_cast<int32_t>(device::CoseAlgorithmIdentifier::kRs256));
  EXPECT_EQ(steps_, Steps{"computerEnded"});
  EXPECT_EQ(made_status_, device::MakeCredentialStatus::kUserConsentDenied);
}

// The computer's page was closed, or its browser, while the phone asked its person.
TEST_F(ComputerRequestTest, ComputerGoesAway) {
  ComputerSignsIn({});
  ASSERT_EQ(steps_, Steps{"key"});
  get_.reset();
  environment_.FastForwardBy(base::Minutes(1));
  ASSERT_EQ(steps_, (Steps{"key", "computerEnded"}));
  EXPECT_EQ(Carried("reason"), "away");
  // The person's press came too late, and does nothing.
  Answer("own");
  Answer("signed", SignedAnswer(5));
  EXPECT_EQ(steps_, (Steps{"key", "computerEnded"}));
}

TEST_F(ComputerRequestTest, NoRelay) {
  // A network that opens no connection, as a phone's with no internet.
  relay_ = std::make_unique<network::TestNetworkContext>();
  Scan(FidoRequestType::kGetAssertion);
  ASSERT_EQ(steps_, Steps{"computerEnded"});
  EXPECT_EQ(Carried("reason"), "offline");
}

TEST_F(ComputerRequestTest, NotACode) {
  phone_->Start("FIDO:/12", Network());
  ASSERT_EQ(steps_, Steps{"computerEnded"});
  EXPECT_EQ(Carried("reason"), "away");
}

}  // namespace
}  // namespace project_b

int main(int argc, char** argv) {
  base::TestSuite suite(argc, argv);
  mojo::core::Init();
  return base::LaunchUnitTests(
      argc, argv, base::BindOnce(&base::TestSuite::Run, base::Unretained(&suite)));
}
