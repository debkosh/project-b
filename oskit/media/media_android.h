// Android's camera, microphone and location permission, through oskit's Media.java (media_android.go).

#ifndef OSKIT_MEDIA_MEDIA_ANDROID_H_
#define OSKIT_MEDIA_MEDIA_ANDROID_H_

#include <jni.h>

int oskit_media_register(JNIEnv* env);
// kind: 0 the camera, 1 the microphone, 2 location.
int oskit_media_allowed(JNIEnv* env, int kind);
// 1 when Location is off for the whole phone.
int oskit_media_location_off(JNIEnv* env);
void oskit_media_ask(JNIEnv* env, int camera, int microphone, int location);
void oskit_media_open_settings(JNIEnv* env, int kind);

#endif  // OSKIT_MEDIA_MEDIA_ANDROID_H_
