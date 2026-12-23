#ifndef PROJECT_B_ENGINE_BROWSER_TAB_SLEEP_H_
#define PROJECT_B_ENGINE_BROWSER_TAB_SLEEP_H_

#include <cstdint>
#include <memory>
#include <string>
#include <vector>

#include "base/functional/callback_forward.h"
#include "base/process/process_handle.h"
#include "components/performance_manager/embedder/performance_manager_lifetime.h"

namespace content {
class WebContents;
}

namespace project_b {

class PageTab;

// Chromium's performance manager with only the parts that tell what a page has of its
// person's: something typed in it, and a live call (docs/sleeping-tabs.md).
std::unique_ptr<performance_manager::PerformanceManagerLifetime>
StartPerformanceManager();

// What of a tab's page keeps it awake, one word each; empty for a page that may sleep.
std::vector<std::string> AwakeReasons(content::WebContents* contents);

// Gives a hidden tab's page back, keeping its history, and says whether content did it. The
// page loads again when the tab is next shown.
void SleepTab(content::WebContents* contents, base::OnceCallback<void(bool)> done);

// One process of ours: its private memory, the tabs with a frame in it, and those of them
// whose page itself is in it. An embedded site's frames, a video's in several tabs, share a
// process across tabs, and may share one with that site's own tab.
struct ProcessMemory {
  base::ProcessId pid = 0;
  std::string kind;
  uint64_t bytes = 0;
  std::vector<int64_t> tabs;
  std::vector<int64_t> pages;
};

// Reads every process's private memory: on a Mac its physical footprint, which is Activity
// Monitor's Memory column. Empty when the reading failed.
void ReadMemory(base::OnceCallback<void(std::vector<ProcessMemory>)> done);

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_TAB_SLEEP_H_
