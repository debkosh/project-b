#include "project_b/engine/browser/storage_scope.h"

namespace project_b {

namespace {
const content::StoragePartitionConfig* g_current = nullptr;
}  // namespace

StorageScope::StorageScope(const content::StoragePartitionConfig& partition)
    : reset_(&g_current, &partition) {}

StorageScope::~StorageScope() = default;

// static
const content::StoragePartitionConfig* StorageScope::Current() {
  return g_current;
}

}  // namespace project_b
