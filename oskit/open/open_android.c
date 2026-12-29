#include "open_android.h"

#include "_cgo_export.h"

static jclass open_;
static jmethodID open_file, reveal, exists, read_, is_default, ask_default, open_link, date_settings;

static void JNICALL DefaultBrowserAnswered(JNIEnv* env, jclass cls, jboolean yes) {
  oskitOpenDefaultBrowser(yes ? 1 : 0);
}

static void JNICALL LinkOpened(JNIEnv* env, jclass cls, jlong id, jboolean opened) {
  oskitOpenLinkOpened(id, opened ? 1 : 0);
}

static void JNICALL Opened(JNIEnv* env, jclass cls, jstring url) {
  const char* u = (*env)->GetStringUTFChars(env, url, NULL);
  oskitOpenURLs((char*)u);
  (*env)->ReleaseStringUTFChars(env, url, u);
}

static void JNICALL Reopened(JNIEnv* env, jclass cls) {
  oskitOpenReopened();
}

int oskit_open_register(JNIEnv* env) {
  jclass c = (*env)->FindClass(env, "io/github/sudiptadeb/oskit/Open");
  if (c == NULL) {
    (*env)->ExceptionClear(env);
    return 0;
  }
  open_ = (jclass)(*env)->NewGlobalRef(env, c);
  (*env)->DeleteLocalRef(env, c);
  open_file = (*env)->GetStaticMethodID(env, open_, "openFile", "(Ljava/lang/String;)V");
  reveal = (*env)->GetStaticMethodID(env, open_, "reveal", "(Ljava/lang/String;)V");
  exists = (*env)->GetStaticMethodID(env, open_, "exists", "(Ljava/lang/String;)I");
  read_ = (*env)->GetStaticMethodID(env, open_, "read", "(Ljava/lang/String;)I");
  is_default = (*env)->GetStaticMethodID(env, open_, "isDefaultBrowser", "()Z");
  ask_default = (*env)->GetStaticMethodID(env, open_, "askDefaultBrowser", "()V");
  open_link = (*env)->GetStaticMethodID(env, open_, "openLink", "(JLjava/lang/String;)V");
  date_settings = (*env)->GetStaticMethodID(env, open_, "openDateSettings", "()V");
  static const JNINativeMethod natives[] = {
      {"defaultBrowserAnswered", "(Z)V", (void*)DefaultBrowserAnswered},
      {"opened", "(Ljava/lang/String;)V", (void*)Opened},
      {"linkOpened", "(JZ)V", (void*)LinkOpened},
      {"reopened", "()V", (void*)Reopened},
  };
  return (*env)->RegisterNatives(env, open_, natives, 4) == JNI_OK;
}

static void WithString(JNIEnv* env, jmethodID method, const char* s) {
  jstring j = (*env)->NewStringUTF(env, s);
  (*env)->CallStaticVoidMethod(env, open_, method, j);
  (*env)->DeleteLocalRef(env, j);
}

void oskit_open_file(JNIEnv* env, const char* path) {
  WithString(env, open_file, path);
}

void oskit_open_reveal(JNIEnv* env, const char* path) {
  WithString(env, reveal, path);
}

// What method, which takes a path and gives an int, says of path; -1 when it throws.
static int IntOf(JNIEnv* env, jmethodID method, const char* path) {
  jstring j = (*env)->NewStringUTF(env, path);
  jint answer = (*env)->CallStaticIntMethod(env, open_, method, j);
  (*env)->DeleteLocalRef(env, j);
  if ((*env)->ExceptionCheck(env)) {
    (*env)->ExceptionClear(env);
    return -1;
  }
  return answer;
}

int oskit_open_exists(JNIEnv* env, const char* path) {
  return IntOf(env, exists, path);
}

int oskit_open_read(JNIEnv* env, const char* path) {
  return IntOf(env, read_, path);
}

int oskit_open_is_default_browser(JNIEnv* env) {
  jboolean yes = (*env)->CallStaticBooleanMethod(env, open_, is_default);
  return !(*env)->ExceptionCheck(env) && yes;
}

void oskit_open_ask_default_browser(JNIEnv* env) {
  (*env)->CallStaticVoidMethod(env, open_, ask_default);
}

void oskit_open_link(JNIEnv* env, int64_t id, const char* link) {
  jstring j = (*env)->NewStringUTF(env, link);
  (*env)->CallStaticVoidMethod(env, open_, open_link, (jlong)id, j);
  (*env)->DeleteLocalRef(env, j);
}

void oskit_open_date_settings(JNIEnv* env) {
  (*env)->CallStaticVoidMethod(env, open_, date_settings);
  if ((*env)->ExceptionCheck(env)) {
    (*env)->ExceptionClear(env);
  }
}
