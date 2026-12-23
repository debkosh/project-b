#include "project_b/engine/browser/tab_sleep.h"

#include <map>
#include <set>
#include <utility>

#include "base/functional/bind.h"
#include "base/functional/callback_helpers.h"
#include "base/memory/weak_ptr.h"
#include "base/process/process.h"
#include "components/performance_manager/embedder/graph_features.h"
#include "components/performance_manager/public/graph/page_node.h"
#include "components/performance_manager/public/performance_manager.h"
#include "content/public/browser/devtools_agent_host.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/render_process_host.h"
#include "content/public/browser/visibility.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_capability_type.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/page_tab.h"
#include "services/resource_coordinator/public/cpp/memory_instrumentation/global_memory_dump.h"
#include "services/resource_coordinator/public/cpp/memory_instrumentation/memory_instrumentation.h"

namespace project_b {

namespace {

const char* Kind(memory_instrumentation::mojom::ProcessType type) {
  using Type = memory_instrumentation::mojom::ProcessType;
  switch (type) {
    case Type::BROWSER:
      return "browser";
    case Type::RENDERER:
      return "renderer";
    case Type::GPU:
      return "gpu";
    case Type::UTILITY:
      return "utility";
    default:
      return "other";
  }
}

void OnMemory(base::OnceCallback<void(std::vector<ProcessMemory>)> done,
              memory_instrumentation::mojom::RequestOutcome outcome,
              std::unique_ptr<memory_instrumentation::GlobalMemoryDump> dump) {
  std::vector<ProcessMemory> out;
  if (outcome != memory_instrumentation::mojom::RequestOutcome::kSuccess || !dump) {
    std::move(done).Run(std::move(out));
    return;
  }
  // Every frame counts, the ones kept for Back too: their memory is the tab's.
  std::map<base::ProcessId, std::set<int64_t>> tabs, pages;
  for (const auto& [id, tab] : Engine::Get()->tabs()) {
    tab->contents()->ForEachRenderFrameHost([&tabs, &pages, id](content::RenderFrameHost* frame) {
      const base::Process& process = frame->GetProcess()->GetProcess();
      if (process.IsValid()) {
        tabs[process.Pid()].insert(id);
        if (frame->IsInPrimaryMainFrame()) {
          pages[process.Pid()].insert(id);
        }
      }
    });
  }
  for (const auto& p : dump->process_dumps()) {
    const std::set<int64_t>& in = tabs[p.pid()];
    const std::set<int64_t>& whole = pages[p.pid()];
    std::string kind = Kind(p.process_type());
    if (p.service_name()) {
      kind += " " + *p.service_name();
    }
    out.push_back({p.pid(), std::move(kind),
                   uint64_t{p.os_dump().private_footprint_kb} * 1024,
                   std::vector<int64_t>(in.begin(), in.end()),
                   std::vector<int64_t>(whole.begin(), whole.end())});
  }
  std::move(done).Run(std::move(out));
}

}  // namespace

std::unique_ptr<performance_manager::PerformanceManagerLifetime>
StartPerformanceManager() {
  return std::make_unique<performance_manager::PerformanceManagerLifetime>(
      performance_manager::GraphFeatures::WithMinimal().EnablePageAggregator(),
      base::DoNothing());
}

std::vector<std::string> AwakeReasons(content::WebContents* contents) {
  std::vector<std::string> out;
  auto add = [&out](bool is, const char* why) {
    if (is) {
      out.push_back(why);
    }
  };
  add(contents->GetVisibility() != content::Visibility::HIDDEN, "shown");
  add(contents->IsLoading(), "loading");
  add(contents->IsCurrentlyAudible(), "playing");
  add(contents->HasPictureInPictureVideo() || contents->HasPictureInPictureDocument(),
      "floating");
  add(contents->IsBeingCaptured(), "captured");
  add(contents->NeedToFireBeforeUnload(), "leave");
  add(contents->GetContentsMimeType() == "application/pdf", "pdf");
  add(content::DevToolsAgentHost::IsDebuggerAttached(contents), "devtools");
  using Capability = content::WebContentsCapabilityType;
  add(contents->IsCapabilityActive(Capability::kUSB) ||
          contents->IsCapabilityActive(Capability::kBluetoothConnected) ||
          contents->IsCapabilityActive(Capability::kHID) ||
          contents->IsCapabilityActive(Capability::kSerial),
      "device");
  if (performance_manager::PerformanceManager::IsAvailable()) {
    base::WeakPtr<performance_manager::PageNode> page =
        performance_manager::PerformanceManager::GetPrimaryPageNodeForWebContents(contents);
    if (page) {
      add(page->HadFormInteraction() || page->HadUserEdits(), "typed");
      add(page->UsesWebRTC(), "call");
    }
  }
  return out;
}

void SleepTab(content::WebContents* contents, base::OnceCallback<void(bool)> done) {
  if (contents->GetVisibility() != content::Visibility::HIDDEN || contents->WasDiscarded()) {
    std::move(done).Run(false);
    return;
  }
  auto [after, refused] = base::SplitOnceCallback(std::move(done));
  contents->Discard(base::BindOnce(std::move(after), true));
  // Content drops the callback, saying nothing, when a navigation is about to commit.
  if (!contents->WasDiscarded()) {
    std::move(refused).Run(false);
  }
}

void ReadMemory(base::OnceCallback<void(std::vector<ProcessMemory>)> done) {
  memory_instrumentation::MemoryInstrumentation::GetInstance()
      ->RequestPrivateMemoryFootprint(base::kNullProcessId,
                                      base::BindOnce(&OnMemory, std::move(done)));
}

}  // namespace project_b
