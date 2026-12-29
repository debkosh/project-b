// Android's opening of files and links, through oskit's Open.java (open_android.go).

#ifndef OSKIT_OPEN_OPEN_ANDROID_H_
#define OSKIT_OPEN_OPEN_ANDROID_H_

#include <jni.h>
#include <stdint.h>

// Finds Open.java and registers its natives, on a Java thread. 0 when it isn't there.
int oskit_open_register(JNIEnv* env);
void oskit_open_file(JNIEnv* env, const char* path);
void oskit_open_reveal(JNIEnv* env, const char* path);
int oskit_open_is_default_browser(JNIEnv* env);
// Whether path, a content:// address or a file's path, is still there: 1, 0, or -1 when
// Android doesn't say.
int oskit_open_exists(JNIEnv* env, const char* path);
// A descriptor of its own to read a content:// address, the caller's to close, or -1.
int oskit_open_read(JNIEnv* env, const char* path);
void oskit_open_ask_default_browser(JNIEnv* env);
// Starts the app for link; oskitOpenLinkOpened answers with id.
void oskit_open_link(JNIEnv* env, int64_t id, const char* link);
// Opens Android's Date & time settings.
void oskit_open_date_settings(JNIEnv* env);

#endif  // OSKIT_OPEN_OPEN_ANDROID_H_
