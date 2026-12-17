// Android's clipboard, through oskit's Clip.java (clip_android.go).

#ifndef OSKIT_CLIP_CLIP_ANDROID_H_
#define OSKIT_CLIP_CLIP_ANDROID_H_

#include <jni.h>

// Finds Clip.java, on a Java thread. 0 when it isn't there.
int oskit_clip_register(JNIEnv* env);
void oskit_clip_copy_secret(JNIEnv* env, const char* secret);
// The text copied, size bytes of UTF-8 the caller frees, or NULL for none.
char* oskit_clip_text(JNIEnv* env, int* size);
// Whether it holds text this app didn't copy since it started.
int oskit_clip_theirs(JNIEnv* env);

#endif  // OSKIT_CLIP_CLIP_ANDROID_H_
