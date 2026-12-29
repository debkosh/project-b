#include "project_b/engine/browser/downloads.h"

#import <Foundation/Foundation.h>

#include <memory>
#include <optional>
#include <string>
#include <utility>

#include "base/apple/foundation_util.h"
#include "base/files/file_path.h"
#include "base/functional/bind.h"
#include "base/task/thread_pool.h"
#include "components/services/quarantine/public/mojom/quarantine.mojom.h"
#include "components/services/quarantine/quarantine_impl.h"
#include "mojo/public/cpp/bindings/callback_helpers.h"
#include "mojo/public/cpp/bindings/pending_receiver.h"
#include "mojo/public/cpp/bindings/self_owned_receiver.h"

namespace project_b {

namespace {

// The file's type, by macOS's name for it, which Chromium's service adds the rest to. Set here for
// downloads alone: an Info.plist's LSFileQuarantineEnabled takes in every file an app writes, the
// profile's own and the apps made of sites (docs/web-apps.md) among them.
void SetType(const base::FilePath& path) {
  @autoreleasepool {
    NSURL* url = base::apple::FilePathToNSURL(path);
    id has = nil;
    if ([url getResourceValue:&has forKey:NSURLQuarantinePropertiesKey error:nil] && has) {
      return;
    }
    [url setResourceValue:@{
          (__bridge NSString*)kLSQuarantineTypeKey : (__bridge NSString*)kLSQuarantineTypeWebDownload
        }
                  forKey:NSURLQuarantinePropertiesKey
                   error:nil];
  }
}

class Quarantine : public quarantine::QuarantineImpl {
 public:
  void QuarantineFile(const base::FilePath& path,
                      const GURL& source,
                      const GURL& referrer,
                      const std::optional<url::Origin>& initiator,
                      const std::string& client_guid,
                      QuarantineFileCallback callback) override {
    // As the app ends the reply is dropped with the main thread's tasks, and a dropped reply is
    // fatal to mojo: that one says the details weren't added, which a download goes on from.
    callback = mojo::WrapCallbackWithDefaultInvokeIfNotRun(
        std::move(callback), quarantine::mojom::QuarantineFileResult::ANNOTATION_FAILED);
    base::ThreadPool::PostTaskAndReply(
        FROM_HERE, {base::MayBlock(), base::TaskPriority::USER_VISIBLE},
        base::BindOnce(&SetType, path),
        base::BindOnce(&Quarantine::Rest, weak_factory_.GetWeakPtr(), path, source, referrer,
                       initiator, client_guid, std::move(callback)));
  }

 private:
  void Rest(const base::FilePath& path,
            const GURL& source,
            const GURL& referrer,
            const std::optional<url::Origin>& initiator,
            const std::string& client_guid,
            QuarantineFileCallback callback) {
    QuarantineImpl::QuarantineFile(path, source, referrer, initiator, client_guid,
                                   std::move(callback));
  }

  base::WeakPtrFactory<Quarantine> weak_factory_{this};
};

}  // namespace

download::QuarantineConnectionCallback Downloads::GetQuarantineConnectionCallback() {
  return base::BindRepeating([](mojo::PendingReceiver<quarantine::mojom::Quarantine> receiver) {
    mojo::MakeSelfOwnedReceiver(std::make_unique<Quarantine>(), std::move(receiver));
  });
}

// A video Go put together from a stream's pieces is a download too. One Chromium saved has its type
// already, and a file of the app's own, such as a crash report, comes with no mime type.
void PublishFile(const base::FilePath& path, const std::string& mime_type) {
  if (!mime_type.empty()) {
    base::ThreadPool::PostTask(FROM_HERE, {base::MayBlock()}, base::BindOnce(&SetType, path));
  }
}

}  // namespace project_b
