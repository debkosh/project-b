#ifndef PROJECT_B_ENGINE_BROWSER_STORAGE_SCOPE_H_
#define PROJECT_B_ENGINE_BROWSER_STORAGE_SCOPE_H_

#include <string>

#include "base/auto_reset.h"
#include "content/public/browser/storage_partition_config.h"

namespace content {
class BrowserContext;
}

namespace project_b {

// A workspace's storage in a profile, and the workspace a storage is of. Main, "", has the
// profile's own. Every other's is in one domain of the profile's context, named by the
// workspace's id and kept on disk, in chromium/Storage/ext/workspace/ in the profile's folder.
content::StoragePartitionConfig WorkspacePartition(content::BrowserContext* context,
                                                   const std::string& workspace);
std::string WorkspaceOf(const content::StoragePartitionConfig& partition);

// Content finds the service worker an event is for, a notification's click or a push, by the
// site alone, and asks ContentBrowserClient which storage the site is in. A site can be in every
// workspace's, so while one of these lives the answer is its partition. Content asks inside the
// call that dispatches, so it lives for that call and no longer. Main thread.
class StorageScope {
 public:
  explicit StorageScope(const content::StoragePartitionConfig& partition);
  ~StorageScope();

  // The partition of the one that lives, or null.
  static const content::StoragePartitionConfig* Current();

 private:
  const content::StoragePartitionConfig partition_;
  base::AutoReset<const content::StoragePartitionConfig*> reset_;
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_STORAGE_SCOPE_H_
