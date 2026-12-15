#include "project_b/engine/browser/badges.h"

#include <memory>
#include <string>
#include <utility>

#include "base/memory/self_deleting.h"
#include "base/numerics/safe_conversions.h"
#include "content/public/browser/document_service.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/render_process_host.h"
#include "content/public/browser/service_worker_version_base_info.h"
#include "content/public/browser/storage_partition.h"
#include "content/public/browser/storage_partition_config.h"
#include "mojo/public/cpp/bindings/message.h"
#include "mojo/public/cpp/bindings/self_owned_receiver.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/hooks.h"
#include "third_party/blink/public/mojom/badging/badging.mojom.h"
#include "url/gurl.h"

namespace project_b::badges {

namespace {

// A workspace's partition is named by its id, and the profile's own has no name
// (Engine::PartitionFor).
std::string WorkspaceOf(content::StoragePartition* partition) {
  return partition->GetConfig().partition_name();
}

void Tell(const std::string& workspace, const GURL& url, bool worker, int64_t count) {
  hooks::Args args;
  args.Str(workspace);
  args.Str(url.spec());
  args.Bool(worker);
  args.Int(count);
  hooks::Fire(PB_EVENT_BADGE, args);
}

int64_t CountOf(const blink::mojom::BadgeValue& value) {
  return value.is_number() ? base::saturated_cast<int64_t>(value.get_number()) : -1;
}

class ForFrame : public content::DocumentService<blink::mojom::BadgeService> {
 public:
  ForFrame(content::RenderFrameHost& frame,
           mojo::PendingReceiver<blink::mojom::BadgeService> receiver,
           base::SelfDeletingPassKey key)
      : DocumentService(frame, std::move(receiver), key) {}

  void SetBadge(blink::mojom::BadgeValuePtr value) override { Say(CountOf(*value)); }
  void ClearBadge() override { Say(0); }

 private:
  ~ForFrame() override = default;

  void Say(int64_t count) {
    Tell(WorkspaceOf(render_frame_host().GetStoragePartition()),
         render_frame_host().GetLastCommittedURL(), /*worker=*/false, count);
  }
};

class ForServiceWorker : public blink::mojom::BadgeService {
 public:
  ForServiceWorker(std::string workspace, GURL scope)
      : workspace_(std::move(workspace)), scope_(std::move(scope)) {}

  void SetBadge(blink::mojom::BadgeValuePtr value) override {
    Tell(workspace_, scope_, /*worker=*/true, CountOf(*value));
  }
  void ClearBadge() override { Tell(workspace_, scope_, /*worker=*/true, 0); }

 private:
  const std::string workspace_;
  const GURL scope_;
};

}  // namespace

// Both leave out fenced frames and third parties, as the standard and Chrome do.
void BindForFrame(content::RenderFrameHost* frame,
                  mojo::PendingReceiver<blink::mojom::BadgeService> receiver) {
  if (frame->IsNestedWithinFencedFrame()) {
    mojo::ReportBadMessage("The Badging API is not allowed in a fenced frame");
    return;
  }
  if (frame->GetStorageKey().IsThirdPartyContext()) {
    return;
  }
  // Ends with its document.
  base::MakeSelfDeleting<ForFrame>(*frame, std::move(receiver));
}

void BindForServiceWorker(const content::ServiceWorkerVersionBaseInfo& worker,
                          mojo::PendingReceiver<blink::mojom::BadgeService> receiver) {
  if (worker.ancestor_frame_type == blink::mojom::AncestorFrameType::kFencedFrame) {
    mojo::ReportBadMessage("The Badging API is not allowed in a fenced frame");
    return;
  }
  auto* process = content::RenderProcessHost::FromID(worker.process_id);
  if (worker.storage_key.IsThirdPartyContext() || !process) {
    return;
  }
  mojo::MakeSelfOwnedReceiver(
      std::make_unique<ForServiceWorker>(WorkspaceOf(process->GetStoragePartition()), worker.scope),
      std::move(receiver));
}

}  // namespace project_b::badges
