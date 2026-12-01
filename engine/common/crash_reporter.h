#ifndef PROJECT_B_ENGINE_COMMON_CRASH_REPORTER_H_
#define PROJECT_B_ENGINE_COMMON_CRASH_REPORTER_H_

#include <string>

#include "base/files/file_path.h"

namespace project_b {

// Chromium's crash reporter, crashpad, in every process (docs/crash-and-error-reports.md),
// set up as content_shell sets it up. A process that crashes leaves a minidump in the
// crash folder, which the app reads into its reports; nothing is ever uploaded: the client
// gives no consent and no upload address.

// Where the browser process keeps its dumps, given before content starts: the profile's
// crashes/ on a desktop. Android's is the app's own data folder's crashes/.
void SetCrashDumpsDir(const base::FilePath& dir);

// Starts crashpad in this process, of process_type ("" for the browser). In the browser on
// Linux and Android, a fault in the Go core's own code goes to Go's handler first, as Go
// turns a bad access in Go into a panic that can be recovered; crashpad takes the rest. In
// every process there, a WebAssembly trap goes to V8 first, as content_shell does.
void StartCrashReporter(const std::string& process_type);

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_COMMON_CRASH_REPORTER_H_
