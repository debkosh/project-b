#ifndef PROJECT_B_ENGINE_BROWSER_NET_LOG_H_
#define PROJECT_B_ENGINE_BROWSER_NET_LOG_H_

namespace content {
class BrowserContext;
}  // namespace content

namespace project_b {

// The net log that always runs (docs/crash-and-error-reports.md): Chromium's own account of
// every request, as net-export saves it, at the default capture level, which leaves out
// cookies and credentials. It goes through the profile's network context's NetLogExporter,
// bounded at 20 MB, which keeps the newest events and drops the oldest, into one of two
// files in the profile, netlog-0.json and netlog-1.json, in turn. The --pb-no-net-log flag
// turns it off.

// Starts the net log of context's profile, once it is open.
void StartNetLog(content::BrowserContext* context);

// Closes the running net log, so its file is complete, and starts the next in the other
// file at once; PB_EVENT_NET_LOG_FINISHED hands over the closed one's path, "" when none
// was running.
void FinishNetLog();

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_NET_LOG_H_
