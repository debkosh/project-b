// Android's icons on the Home screen, through oskit's Launcher.java (launcher_android.go).

#ifndef OSKIT_LAUNCHER_LAUNCHER_ANDROID_H_
#define OSKIT_LAUNCHER_LAUNCHER_ANDROID_H_

#include <jni.h>

// Finds Launcher.java and registers its natives, on a Java thread. 0 when it isn't there.
int oskit_launcher_register(JNIEnv* env);
int oskit_launcher_works(JNIEnv* env);
void oskit_launcher_set(JNIEnv* env, const char* id, const char* name, const char* icon);
void oskit_launcher_remove(JNIEnv* env, const char* id);

#endif  // OSKIT_LAUNCHER_LAUNCHER_ANDROID_H_
