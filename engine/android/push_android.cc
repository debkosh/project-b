#include "base/android/jni_android.h"
#include "base/functional/bind.h"
#include "base/time/time.h"
#include "content/public/browser/browser_context.h"
#include "project_b/engine/browser/browser_main_parts.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/go.h"
#include "project_b/engine/browser/push.h"
#include "project_b/engine/browser/timeline.h"

// Must come after all headers that specialize FromJniType() / ToJniType().
#include "project_b/engine/android/jni_headers/Pushes_jni.h"

using base::android::AttachCurrentThread;

namespace project_b {

// The native side of Pushes.java.

// The app's start for a push: BrowserWindow's, without a window.
static void JNI_Pushes_Start(JNIEnv* env, int64_t go_table, int64_t process_age_ms) {
  SetGo(reinterpret_cast<const PBGoCalls*>(go_table));
  timeline::Start(ProfileDir(), base::Milliseconds(process_age_ms));
  BrowserMainParts::Get()->StartApp(std::string(), /*skip_welcome=*/false);
}

static void JNI_Pushes_Listen(JNIEnv* env) {
  auto* push = static_cast<Push*>(Engine::Get()->browser_context()->GetPushMessagingService());
  push->Listen(base::BindOnce([] { Java_Pushes_listening(AttachCurrentThread()); }),
               base::BindRepeating([] { Java_Pushes_handled(AttachCurrentThread()); }));
}

static void JNI_Pushes_Stop(JNIEnv* env) {
  Go().stop();
}

}  // namespace project_b

DEFINE_JNI(Pushes)
