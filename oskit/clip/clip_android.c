#include "clip_android.h"

#include <stdlib.h>

static jclass clip;
static jmethodID copy_secret;
static jmethodID text;
static jmethodID theirs;

int oskit_clip_register(JNIEnv* env) {
  jclass c = (*env)->FindClass(env, "io/github/sudiptadeb/oskit/Clip");
  if (c == NULL) {
    (*env)->ExceptionClear(env);
    return 0;
  }
  clip = (jclass)(*env)->NewGlobalRef(env, c);
  (*env)->DeleteLocalRef(env, c);
  copy_secret = (*env)->GetStaticMethodID(env, clip, "copySecret", "(Ljava/lang/String;)V");
  text = (*env)->GetStaticMethodID(env, clip, "text", "()[B");
  theirs = (*env)->GetStaticMethodID(env, clip, "theirs", "()Z");
  return copy_secret != NULL && text != NULL && theirs != NULL;
}

void oskit_clip_copy_secret(JNIEnv* env, const char* secret) {
  jstring t = (*env)->NewStringUTF(env, secret);
  (*env)->CallStaticVoidMethod(env, clip, copy_secret, t);
  (*env)->DeleteLocalRef(env, t);
}

int oskit_clip_theirs(JNIEnv* env) {
  jboolean is = (*env)->CallStaticBooleanMethod(env, clip, theirs);
  if ((*env)->ExceptionCheck(env)) {
    (*env)->ExceptionDescribe(env);
    (*env)->ExceptionClear(env);
    return 0;
  }
  return is;
}

char* oskit_clip_text(JNIEnv* env, int* size) {
  *size = 0;
  jbyteArray b = (jbyteArray)(*env)->CallStaticObjectMethod(env, clip, text);
  if ((*env)->ExceptionCheck(env)) {
    (*env)->ExceptionDescribe(env);
    (*env)->ExceptionClear(env);
    return NULL;
  }
  if (b == NULL) {
    return NULL;
  }
  jsize n = (*env)->GetArrayLength(env, b);
  char* out = (char*)malloc(n > 0 ? n : 1);
  if (out != NULL) {
    (*env)->GetByteArrayRegion(env, b, 0, n, (jbyte*)out);
    *size = n;
  }
  (*env)->DeleteLocalRef(env, b);
  return out;
}
