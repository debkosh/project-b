// Android's half of the Go core's system calls (core/system/platform, docs/layers.md):
// go_table.c makes each through JNI to Java's GoSystem, and hands Go the table with
// PBSetSystemCalls as the library is handed to Java, before Go starts. Any of Go's threads may call them: each
// attaches to the JavaVM, and Java hops to the main thread where it needs the activity. An
// answer comes back to Go on the main thread, after the call that asked has returned. The
// engine never sees these.

#ifndef PROJECT_B_ENGINE_ABI_PB_SYSTEM_ANDROID_H_
#define PROJECT_B_ENGINE_ABI_PB_SYSTEM_ANDROID_H_

#include <stdint.h>

typedef struct PBSystemCalls {
  // Checks the person is the phone's owner, in Android's own sheet (BiometricPrompt): a
  // fingerprint, a face or the screen lock, under title and subtitle. How it ended reaches
  // Go as PBSystemPersonVerified(id, 0 verified, 1 not, 2 no screen lock), on the main
  // thread. Cancel takes the sheet of check id away.
  void (*verify_person)(int32_t id, const char* title, const char* subtitle);
  void (*cancel_person)(int32_t id);
  // Opens the QR scanner's own screen over the app, under prompt (ZXing's, in
  // engine/android/third_party/zxing): it asks for the camera the first time. How it ended
  // reaches Go as PBSystemCodeScanned(id, text, 1), or (id, "", 0) when the person left it
  // or it couldn't open, on the main thread.
  void (*scan_code)(int32_t id, const char* prompt);
  // Opens the scanner for a code of any kind (ScanActivity.java), in the app's look, its
  // theme and tones as JSON. It asks Go what to say of each code it reads, PBSystemCodeRead,
  // and tells it a press on that, PBSystemCodePressed, both on the main thread.
  void (*scan_codes)(const char* look);
  // Asks for what a signal to a computer close by needs: Android 12's Nearby devices, and
  // Bluetooth on. PBSystemBluetoothAnswered(id, 0 on, 1 not allowed, 2 left off) follows on
  // the main thread.
  void (*ask_bluetooth)(int32_t id);
  // What Android says of the app's processes that ended, newest first, for a crash report
  // (ProcessEnds.java): each one's reason, signal and memory, renderers' among them. The
  // text is malloc'd, for the caller to free; NULL when it can't be had.
  char* (*process_ends)(void);
  // Has Android start the app again once it has quit, as Settings' Relaunch asks: the
  // activity's end, after Go has stopped, hands it to ProcessPhoenix (BrowserActivity.java).
  void (*relaunch_after_quit)(void);
  // Whether Android's Battery Saver is on, from any thread, answered at once.
  int32_t (*saving_power)(void);
} PBSystemCalls;

#endif  // PROJECT_B_ENGINE_ABI_PB_SYSTEM_ANDROID_H_
