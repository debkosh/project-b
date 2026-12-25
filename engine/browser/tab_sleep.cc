#include "project_b/engine/browser/tab_sleep.h"

#include <map>
#include <set>
#include <utility>

#include "base/functional/bind.h"
#include "base/functional/callback_helpers.h"
#include "base/json/json_writer.h"
#include "base/memory/weak_ptr.h"
#include "base/process/process.h"
#include "base/system/sys_info.h"
#include "base/values.h"
#include "components/performance_manager/embedder/graph_features.h"
#include "components/performance_manager/public/graph/frame_node.h"
#include "components/performance_manager/public/graph/page_node.h"
#include "components/performance_manager/public/performance_manager.h"
#include "content/public/browser/devtools_agent_host.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/render_process_host.h"
#include "content/public/browser/visibility.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_capability_type.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/page_tab.h"
#include "project_b/engine/buildflags/buildflags.h"
#include "services/network/public/mojom/network_service.mojom.h"
#include "services/resource_coordinator/public/cpp/memory_instrumentation/global_memory_dump.h"
#include "services/resource_coordinator/public/cpp/memory_instrumentation/memory_instrumentation.h"

#if BUILDFLAG(PB_EXTENSIONS)
#include "extensions/browser/extensions_browser_client.h"
#include "extensions/browser/process_map.h"
#endif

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

// Whether a process runs an extension: its pages, or its worker alone. Asked only in the
// profile extensions run in: Get makes a map for any other, which keeps a pointer to it past
// its end, and our own pages' profile then failed the quit's dangling pointer check
// (docs/fragility.md).
bool RunsExtension(content::RenderProcessHost* host) {
#if BUILDFLAG(PB_EXTENSIONS)
  content::BrowserContext* context = host->GetBrowserContext();
  // No client while extensions are switched off.
  auto* client = extensions::ExtensionsBrowserClient::Get();
  return client && client->IsValidContext(context) &&
         extensions::ProcessMap::Get(context)->Contains(host->GetID());
#else
  return false;
#endif
}

base::ListValue Numbers(const std::vector<int64_t>& ids) {
  base::ListValue out;
  for (int64_t id : ids) {
    out.Append(static_cast<int>(id));
  }
  return out;
}

void Tell(const std::vector<ProcessMemory>& processes) {
  base::ListValue list;
  for (const ProcessMemory& p : processes) {
    base::ListValue sites;
    for (const std::string& site : p.sites) {
      sites.Append(site);
    }
    list.Append(base::DictValue()
                    .Set("kind", p.kind)
                    .Set("bytes", static_cast<double>(p.bytes))
                    .Set("tabs", Numbers(p.tabs))
                    .Set("pages", Numbers(p.pages))
                    .Set("sites", std::move(sites)));
  }
  hooks::Args args;
  // Whole numbers without ".0", which Go doesn't read as one.
  args.Str(base::WriteJsonWithOptions(base::DictValue()
                               .Set("computer", static_cast<double>(
                                                    base::SysInfo::AmountOfTotalPhysicalMemory()
                                                        .InBytes()))
                               .Set("processes", std::move(list)),
                           base::JSONWriter::OPTIONS_OMIT_DOUBLE_TYPE_PRESERVATION)
               .value_or("{}"));
  hooks::Fire(PB_EVENT_MEMORY_READ, args);
}

void OnMemory(memory_instrumentation::mojom::RequestOutcome outcome,
              std::unique_ptr<memory_instrumentation::GlobalMemoryDump> dump) {
  std::vector<ProcessMemory> out;
  // The engine may have ended since it was asked.
  if (!Engine::Get()) {
    return;
  }
  if (outcome != memory_instrumentation::mojom::RequestOutcome::kSuccess || !dump) {
    Tell(out);
    return;
  }
  struct In {
    std::set<int64_t> tabs, pages;
    std::set<std::string> sites;
    bool extension = false;
  };
  std::map<base::ProcessId, In> in;
  for (auto it = content::RenderProcessHost::AllHostsIterator(); !it.IsAtEnd(); it.Advance()) {
    content::RenderProcessHost* host = it.GetCurrentValue();
    if (host->GetProcess().IsValid()) {
      in[host->GetProcess().Pid()].extension = RunsExtension(host);
    }
  }
  // Every frame counts, the ones kept for Back too: their memory is the tab's.
  for (const auto& [id, tab] : Engine::Get()->tabs()) {
    tab->contents()->ForEachRenderFrameHost([&in, id](content::RenderFrameHost* frame) {
      const base::Process& process = frame->GetProcess()->GetProcess();
      if (!process.IsValid()) {
        return;
      }
      In& p = in[process.Pid()];
      p.tabs.insert(id);
      if (frame->IsInPrimaryMainFrame()) {
        p.pages.insert(id);
      } else if (!frame->GetLastCommittedOrigin().host().empty()) {
        p.sites.insert(frame->GetLastCommittedOrigin().host());
      }
    });
  }
  for (const auto& p : dump->process_dumps()) {
    const In& has = in[p.pid()];
    std::string kind = has.extension ? "extension" : Kind(p.process_type());
    if (kind == "utility" && p.service_name() == network::mojom::NetworkService::Name_) {
      kind = "network";
    }
    out.push_back({p.pid(), std::move(kind),
                   uint64_t{p.os_dump().private_footprint_kb} * 1024,
                   std::vector<int64_t>(has.tabs.begin(), has.tabs.end()),
                   std::vector<int64_t>(has.pages.begin(), has.pages.end()),
                   std::vector<std::string>(has.sites.begin(), has.sites.end())});
  }
  Tell(out);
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
  add(contents->IsBeingCaptured(), "call");
  add(contents->NeedToFireBeforeUnload(), "leave");
  add(contents->GetContentsMimeType() == "application/pdf", "document");
  add(content::DevToolsAgentHost::IsDebuggerAttached(contents), "devtools");
  using Capability = content::WebContentsCapabilityType;
  add(contents->IsCapabilityActive(Capability::kUSB) ||
          contents->IsCapabilityActive(Capability::kBluetoothConnected) ||
          contents->IsCapabilityActive(Capability::kHID) ||
          contents->IsCapabilityActive(Capability::kSerial),
      "device");
  using performance_manager::PerformanceManager;
  base::WeakPtr<performance_manager::PageNode> page =
      PerformanceManager::IsAvailable()
          ? PerformanceManager::GetPrimaryPageNodeForWebContents(contents)
          : nullptr;
  // A camera, a microphone or a shared screen counts with no connection too, as a page that
  // records has.
  bool known = !!page, capturing = false;
  contents->GetPrimaryMainFrame()->ForEachRenderFrameHost(
      [&known, &capturing](content::RenderFrameHost* frame) {
        base::WeakPtr<performance_manager::FrameNode> node =
            PerformanceManager::IsAvailable()
                ? PerformanceManager::GetFrameNodeForRenderFrameHost(frame)
                : nullptr;
        if (node) {
          capturing = capturing || node->IsCapturingMediaStream();
        } else if (frame->IsRenderFrameLive()) {
          known = false;
        }
      });
  add(!known, "unknown");
  add(page && (page->HadFormInteraction() || page->HadUserEdits()), "typed");
  add(capturing || (page && page->UsesWebRTC()), "call");
  return out;
}

bool SleepTab(content::WebContents* contents) {
  if (contents->GetVisibility() != content::Visibility::HIDDEN || contents->WasDiscarded()) {
    return false;
  }
  contents->Discard(base::DoNothing());
  // Content leaves a page be, saying nothing, when a navigation is about to commit.
  return contents->WasDiscarded();
}

void ReadMemory() {
  memory_instrumentation::MemoryInstrumentation::GetInstance()
      ->RequestPrivateMemoryFootprint(base::kNullProcessId, base::BindOnce(&OnMemory));
}

}  // namespace project_b
