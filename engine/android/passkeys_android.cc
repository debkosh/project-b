// A phone's passkey requests (docs/passkeys.md, Our own passkeys): content hands them to Java
// alone, so Passkeys.java is each frame's authenticator, and this carries its word of a
// request to Go as the Mac's PasskeyRequest does, a dialog of kind passkey with steps, and
// Go's answers back. A computer's request, whose QR code the person scanned, has no page: it
// is ComputerRequest's, and goes to Go the same way.

#include <memory>
#include <string>
#include <utility>

#include "base/android/jni_android.h"
#include "base/android/jni_array.h"
#include "base/android/jni_string.h"
#include "base/functional/bind.h"
#include "base/json/json_writer.h"
#include "base/memory/weak_ptr.h"
#include "base/no_destructor.h"
#include "base/strings/string_number_conversions.h"
#include "content/public/browser/browser_context.h"
#include "content/public/browser/storage_partition.h"
#include "content/public/browser/web_contents.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/android/jni_headers/Passkeys_jni.h"
#include "project_b/engine/android/passkeys_android.h"
#include "project_b/engine/browser/computer_request.h"
#include "project_b/engine/browser/dialogs.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/timeline.h"

namespace project_b {

using base::android::AttachCurrentThread;
using base::android::ConvertJavaStringToUTF8;
using base::android::ConvertUTF8ToJavaString;

namespace {

void FireStep(int64_t id, const std::string& name, const std::string& carries) {
  timeline::Mark("passkey.step", "dialog=" + base::NumberToString(id) + " step=" + name);
  hooks::Args args;
  args.Int(id);
  args.Str(name);
  args.Str(carries);
  hooks::Fire(PB_EVENT_PASSKEY_STEP, args);
}

// The last code the person scanned, and Go's id for it.
struct Computer {
  int64_t id = 0;
  std::unique_ptr<ComputerRequest> request;
};

Computer& TheComputer() {
  static base::NoDestructor<Computer> computer;
  return *computer;
}

// The phone's Bluetooth signal, which Passkeys.java sends until this goes.
class Advert : public ComputerRequest::Advert {
 public:
  explicit Advert(base::span<const uint8_t> payload) {
    JNIEnv* env = AttachCurrentThread();
    signal_.Reset(Java_Passkeys_startSignal(env, base::android::ToJavaByteArray(env, payload)));
  }
  ~Advert() override {
    if (signal_) {
      Java_Passkeys_stopSignal(AttachCurrentThread(), signal_);
    }
  }

 private:
  base::android::ScopedJavaGlobalRef<jobject> signal_;
};

}  // namespace

void AnswerComputer(content::BrowserContext* context, int64_t id, const std::string& code) {
  Computer& computer = TheComputer();
  computer.id = id;
  computer.request = std::make_unique<ComputerRequest>(
      base::BindRepeating(
          [](int64_t id, const std::string& name, base::DictValue carries) {
            FireStep(id, name, *base::WriteJson(carries));
          },
          id),
      base::BindRepeating([](base::span<const uint8_t, device::cablev2::kAdvertSize> payload)
                              -> std::unique_ptr<ComputerRequest::Advert> {
        return std::make_unique<Advert>(payload);
      }));
  computer.request->Start(
      code, base::BindRepeating(
                [](base::WeakPtr<content::BrowserContext> context)
                    -> network::mojom::NetworkContext* {
                  return context ? context->GetDefaultStoragePartition()->GetNetworkContext()
                                 : nullptr;
                },
                context->GetWeakPtr()));
}

void AnswerPasskey(int64_t id, const std::string& action, const std::string& text) {
  if (id < 0) {
    Computer& computer = TheComputer();
    if (id == computer.id) {
      computer.request->Answer(action, text);
    }
    return;
  }
  JNIEnv* env = AttachCurrentThread();
  Java_Passkeys_answer(env, id, ConvertUTF8ToJavaString(env, action),
                       ConvertUTF8ToJavaString(env, text));
}

static int64_t JNI_Passkeys_Open(JNIEnv* env,
                                 const jni_zero::JavaRef<jobject>& jcontents,
                                 const jni_zero::JavaRef<jstring>& jsite,
                                 const jni_zero::JavaRef<jstring>& jorigin) {
  std::string site = ConvertJavaStringToUTF8(env, jsite);
  std::string origin = ConvertJavaStringToUTF8(env, jorigin);
  int64_t tab = hooks::TabOf(content::WebContents::FromJavaWebContents(jcontents));
  if (tab <= 0) {
    return 0;
  }
  int64_t id = Dialogs::Get()->NextId();
  hooks::Args args;
  args.Int(id);
  args.Int(tab);
  args.Int(PB_DIALOG_PASSKEY);
  args.Str(site);
  args.Str(std::string());
  args.Str(origin);
  args.Bool(false);
  hooks::Fire(PB_EVENT_DIALOG_OPENED, args);
  return id;
}

static void JNI_Passkeys_Step(JNIEnv* env,
                              int64_t id,
                              const jni_zero::JavaRef<jstring>& jname,
                              const jni_zero::JavaRef<jstring>& jcarries) {
  FireStep(id, ConvertJavaStringToUTF8(env, jname), ConvertJavaStringToUTF8(env, jcarries));
}

static void JNI_Passkeys_Closed(JNIEnv* env, int64_t id) {
  hooks::Args args;
  args.Int(id);
  hooks::Fire(PB_EVENT_DIALOG_CLOSED, args);
}

}  // namespace project_b

DEFINE_JNI(Passkeys)
