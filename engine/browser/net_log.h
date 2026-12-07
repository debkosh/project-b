#ifndef PROJECT_B_ENGINE_BROWSER_NET_LOG_H_
#define PROJECT_B_ENGINE_BROWSER_NET_LOG_H_

namespace content {
class BrowserContext;
}  // namespace content

namespace project_b {

// The net log that always runs (docs/crash-and-error-reports.md): Chromium's own account of
// every request, as net-export saves it, at the default capture level, which leaves out
// cookies and credentials. It goes through the profile's network context's NetLogExporter
// into one of two files in the profile, netlog-0.json and netlog-1.json, in turn: it goes on
// in the other once its own passes 10 MB, so the two keep about 20 MB. The --pb-no-net-log
// flag turns it off.

// Starts the net log of context's profile, once it is open.
void StartNetLog(content::BrowserContext* context);

// Closes the running net log, so its file is complete, and starts the next in the other
// file at once; PB_EVENT_NET_LOG_FINISHED hands over the closed one's path, "" when none
// was running.
void FinishNetLog();

// Stops the net log for good and lets go of the profile, before the profile is destroyed:
// the log's state outlives it, and a pointer to it left there fails PartitionAlloc's
// dangling-pointer check at exit.
void StopNetLog();

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_NET_LOG_H_
