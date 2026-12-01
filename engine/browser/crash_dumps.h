#ifndef PROJECT_B_ENGINE_BROWSER_CRASH_DUMPS_H_
#define PROJECT_B_ENGINE_BROWSER_CRASH_DUMPS_H_

#include <string>

namespace project_b {

// The newest crash dumps crashpad kept, up to newest of them, read as text for a report
// (docs/crash-and-error-reports.md): each one's time, process, signal or exception,
// Chromium's message (the LOG_FATAL crash key, a failed CHECK's file, line and words), its
// other crash keys, and the crashing thread's frames, each as module, offset and the
// module's build id, walked by frame pointers. "" when there is none.
std::string CrashDumpsText(int newest);

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_CRASH_DUMPS_H_
