// //extensions/common alone is compiled with this first (tools/android-content-build.sh). Its
// command.cc knows desktop Android and no other, and Chromium has IS_DESKTOP_ANDROID for a whole
// build or not at all: on for all of it, it changes content, Blink and WebUI too.

#ifndef PROJECT_B_ENGINE_ANDROID_DESKTOP_EXTENSIONS_H_
#define PROJECT_B_ENGINE_ANDROID_DESKTOP_EXTENSIONS_H_

#include "build/android_buildflags.h"

#undef BUILDFLAG_INTERNAL_IS_DESKTOP_ANDROID
#define BUILDFLAG_INTERNAL_IS_DESKTOP_ANDROID() (1)

#endif  // PROJECT_B_ENGINE_ANDROID_DESKTOP_EXTENSIONS_H_
