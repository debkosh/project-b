#include "project_b/engine/browser/storage_scope.h"

namespace project_b {

namespace {
constexpr char kWorkspaceDomain[] = "workspace";

const content::StoragePartitionConfig* g_current = nullptr;
}  // namespace

content::StoragePartitionConfig WorkspacePartition(content::BrowserContext* context,
                                                   const std::string& workspace) {
  return workspace.empty() ? content::StoragePartitionConfig::CreateDefault(context)
                           : content::StoragePartitionConfig::Create(
                                 context, kWorkspaceDomain, workspace, /*in_memory=*/false);
}

std::string WorkspaceOf(const content::StoragePartitionConfig& partition) {
  return partition.partition_domain() == kWorkspaceDomain ? partition.partition_name()
                                                          : std::string();
}

StorageScope::StorageScope(const content::StoragePartitionConfig& partition)
    : partition_(partition), reset_(&g_current, &partition_) {}

StorageScope::~StorageScope() = default;

// static
const content::StoragePartitionConfig* StorageScope::Current() {
  return g_current;
}

}  // namespace project_b
