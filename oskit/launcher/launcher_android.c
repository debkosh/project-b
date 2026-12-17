#include "launcher_android.h"

#include "_cgo_export.h"

static jclass launcher;
static jmethodID works, set, remove_;

static void JNICALL Opened(JNIEnv* env, jclass cls, jstring id) {
  const char* s = (*env)->GetStringUTFChars(env, id, NULL);
  oskitLauncherOpened((char*)s);
  (*env)->ReleaseStringUTFChars(env, id, s);
}

static void JNICALL Failed(JNIEnv* env, jclass cls, jstring why) {
  const char* s = (*env)->GetStringUTFChars(env, why, NULL);
  oskitLauncherFailed((char*)s);
  (*env)->ReleaseStringUTFChars(env, why, s);
}

int oskit_launcher_register(JNIEnv* env) {
  jclass c = (*env)->FindClass(env, "io/github/sudiptadeb/oskit/Launcher");
  if (c == NULL) {
    (*env)->ExceptionClear(env);
    return 0;
  }
  launcher = (jclass)(*env)->NewGlobalRef(env, c);
  (*env)->DeleteLocalRef(env, c);
  works = (*env)->GetStaticMethodID(env, launcher, "works", "()Z");
  set = (*env)->GetStaticMethodID(env, launcher, "set",
                                  "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V");
  remove_ = (*env)->GetStaticMethodID(env, launcher, "remove", "(Ljava/lang/String;)V");
  static const JNINativeMethod natives[] = {
      {"opened", "(Ljava/lang/String;)V", (void*)Opened},
      {"failed", "(Ljava/lang/String;)V", (void*)Failed},
  };
  return (*env)->RegisterNatives(env, launcher, natives, 2) == JNI_OK;
}

int oskit_launcher_works(JNIEnv* env) {
  jboolean yes = (*env)->CallStaticBooleanMethod(env, launcher, works);
  if ((*env)->ExceptionCheck(env)) {
    (*env)->ExceptionClear(env);
    return 0;
  }
  return yes;
}

void oskit_launcher_set(JNIEnv* env, const char* id, const char* name, const char* icon) {
  jstring i = (*env)->NewStringUTF(env, id);
  jstring n = (*env)->NewStringUTF(env, name);
  jstring p = (*env)->NewStringUTF(env, icon);
  (*env)->CallStaticVoidMethod(env, launcher, set, i, n, p);
  (*env)->DeleteLocalRef(env, i);
  (*env)->DeleteLocalRef(env, n);
  (*env)->DeleteLocalRef(env, p);
}

void oskit_launcher_remove(JNIEnv* env, const char* id) {
  jstring i = (*env)->NewStringUTF(env, id);
  (*env)->CallStaticVoidMethod(env, launcher, remove_, i);
  (*env)->DeleteLocalRef(env, i);
}
