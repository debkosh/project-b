#ifndef PROJECT_B_ENGINE_BROWSER_PERMISSIONS_H_
#define PROJECT_B_ENGINE_BROWSER_PERMISSIONS_H_

#include <cstddef>
#include <cstdint>
#include <string>
#include <vector>

#include "base/functional/callback.h"
#include "base/memory/weak_ptr.h"
#include "content/public/browser/permission_controller_delegate.h"
#include "content/public/browser/web_contents_delegate.h"

namespace project_b {

// What a page may use (docs/daily-driver.md): the adapter between content's permissions
// and Go's. Every request and every read goes to Go, by the kind's name and our statuses;
// Go decides, and answers a request later, with Answer. Content's types stop here.
class Permissions : public content::PermissionControllerDelegate {
 public:
  Permissions();
  Permissions(const Permissions&) = delete;
  Permissions& operator=(const Permissions&) = delete;
  ~Permissions() override;

  // Go's answer to a request: a PBPermissionStatus for each of its kinds. A request
  // answered already is ignored.
  static void Answer(uint32_t request, const int32_t* statuses, size_t count);

  // What sites are allowed has changed: every page that uses or watches a permission is told
  // of its new answer, once Go's call has returned.
  static void Changed();

  // A page's download about to start (docs/video-streams.md), asked of Go as a request of
  // our own kind, "automatic-downloads", from the origin of contents' page: clicked says a
  // click or a key reached the page since its last download. allowed hears whether it goes;
  // Go may ask the person first.
  static void AskDownload(content::WebContents* contents,
                          bool clicked,
                          base::OnceCallback<void(bool)> allowed);

  // Whether a page may see its devices' names (enumerateDevices): as it may use them.
  static bool CheckMediaAccess(content::RenderFrameHost* frame,
                               const url::Origin& origin,
                               blink::mojom::MediaStreamType type);

  // Whether the person has this moment said yes to the frame's question to read the clipboard,
  // with its tab in front: that read goes, however long they took. Later ones need a press.
  static bool JustAllowedClipboard(content::RenderFrameHost* frame);

  // getUserMedia's camera and microphone: asks this delegate, as any request does, and
  // gives the page the devices it was allowed, the ones it named or the system's first.
  static void RequestMediaAccess(content::WebContents* contents,
                                 const content::MediaStreamRequest& request,
                                 content::MediaResponseCallback callback);

  void RequestPermissionsFromCurrentDocument(
      content::RenderFrameHost* render_frame_host,
      const content::PermissionRequestDescription& request_description,
      base::OnceCallback<void(const std::vector<content::PermissionResult>&)>
          callback) override;
  blink::mojom::PermissionStatus GetPermissionStatus(
      const blink::mojom::PermissionDescriptorPtr& permission_descriptor,
      const GURL& requesting_origin,
      const GURL& embedding_origin) override;
  content::PermissionResult GetPermissionResultForOriginWithoutContext(
      const blink::mojom::PermissionDescriptorPtr& permission_descriptor,
      const url::Origin& requesting_origin,
      const url::Origin& embedding_origin) override;
  content::PermissionResult GetPermissionResultForCurrentDocument(
      const blink::mojom::PermissionDescriptorPtr& permission_descriptor,
      content::RenderFrameHost* render_frame_host,
      bool should_include_device_status) override;
  content::PermissionResult GetPermissionResultForWorker(
      const blink::mojom::PermissionDescriptorPtr& permission_descriptor,
      content::RenderProcessHost* render_process_host,
      const GURL& worker_origin) override;
  void ResetPermission(blink::PermissionType permission,
                       const GURL& requesting_origin,
                       const GURL& embedding_origin) override;
  void OnPermissionStatusChangeSubscriptionAdded(
      content::PermissionController::SubscriptionId subscription_id) override;

 private:
  // Tells the pages of this profile whose answer has changed.
  void TellSubscribers();
  // A subscription's answer as Go gives it now.
  static blink::mojom::PermissionStatus StatusNow(
      const content::PermissionResultSubscription& subscription);

  // A kind's status for origin in tab's page, 0 for none, as Go says it.
  static blink::mojom::PermissionStatus StatusOf(
      const blink::mojom::PermissionDescriptorPtr& descriptor,
      int64_t tab,
      const url::Origin& origin);
  static blink::mojom::PermissionStatus StatusOf(const std::string& kind,
                                                 int64_t tab,
                                                 const url::Origin& origin);

  base::WeakPtrFactory<Permissions> weak_factory_{this};
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_PERMISSIONS_H_
