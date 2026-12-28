#include "project_b/engine/browser/screen_share.h"

#include <optional>
#include <utility>

#include "base/functional/bind.h"
#include "base/functional/callback_helpers.h"
#include "base/mac/mac_util.h"
#include "base/task/bind_post_task.h"
#include "content/public/browser/browser_task_traits.h"
#include "content/public/browser/browser_thread.h"
#include "content/public/browser/desktop_capture.h"
#include "content/public/browser/desktop_media_id.h"
#include "media/mojo/mojom/display_media_information.mojom.h"
#include "third_party/blink/public/common/mediastream/media_stream_request.h"
#include "third_party/blink/public/mojom/mediastream/media_stream.mojom.h"

namespace project_b {
namespace screen_share {

namespace {

using blink::mojom::MediaStreamRequestResult;
using content::DesktopMediaID;

// The answer, once: the picker says exactly one of picked, cancelled and failed.
void Answer(blink::mojom::MediaStreamType video_type,
            DesktopMediaID::Type type,
            content::MediaResponseCallback callback,
            MediaStreamRequestResult result,
            DesktopMediaID::Id id) {
  blink::mojom::StreamDevicesSet set;
  if (result != MediaStreamRequestResult::OK) {
    std::move(callback).Run(set, result, nullptr);
    return;
  }
  DesktopMediaID picked(type, id);
  picked.id_type = DesktopMediaID::IdType::kNativePickerSession;
  blink::MediaStreamDevice device(video_type, picked.ToString(),
                                  type == DesktopMediaID::TYPE_SCREEN
                                      ? "Screen"
                                      : "Window");
  device.display_media_info = media::mojom::DisplayMediaInformation::New(
      type == DesktopMediaID::TYPE_SCREEN
          ? media::mojom::DisplayCaptureSurfaceType::MONITOR
          : media::mojom::DisplayCaptureSurfaceType::WINDOW,
      /*logical_surface=*/true, media::mojom::CursorCaptureType::ALWAYS,
      /*capture_handle=*/nullptr, /*initial_zoom_level=*/100);
  set.stream_devices.emplace_back(blink::mojom::StreamDevices::New());
  set.stream_devices[0]->video_device = device;
  std::move(callback).Run(set, MediaStreamRequestResult::OK, nullptr);
}

}  // namespace

bool Available() {
  // As content's own MaybeCreateNativeScreenCapturePicker has it.
  return base::mac::MacOSVersion() >= 26'04'00;
}

void Pick(const content::MediaStreamRequest& request,
          content::MediaResponseCallback callback) {
  // The picker shows windows or screens, never both: a page's own wish decides, else windows,
  // which show others the least.
  const DesktopMediaID::Type type =
      request.preferred_display_surface ==
              blink::mojom::PreferredDisplaySurface::MONITOR
          ? DesktopMediaID::TYPE_SCREEN
          : DesktopMediaID::TYPE_WINDOW;
  // The picker answers on another thread, through one of three callbacks.
  auto answer = base::BindPostTask(
      content::GetUIThreadTaskRunner({}),
      base::BindOnce(&Answer, request.video_type, type, std::move(callback)));
  auto [picked, rest] = base::SplitOnceCallback(std::move(answer));
  auto [cancelled, failed] = base::SplitOnceCallback(std::move(rest));
  content::GetIOThreadTaskRunner({})->PostTask(
      FROM_HERE,
      base::BindOnce(
          &content::desktop_capture::OpenNativeScreenCapturePicker, type,
          base::DoNothing(),
          base::BindOnce(
              [](base::OnceCallback<void(MediaStreamRequestResult,
                                         DesktopMediaID::Id)> done,
                 webrtc::DesktopCapturer::Source source) {
                std::move(done).Run(MediaStreamRequestResult::OK, source.id);
              },
              std::move(picked)),
          base::BindOnce(std::move(cancelled),
                         MediaStreamRequestResult::PERMISSION_DENIED_BY_USER,
                         DesktopMediaID::kNullId),
          base::BindOnce(std::move(failed),
                         MediaStreamRequestResult::PERMISSION_DENIED_BY_SYSTEM,
                         DesktopMediaID::kNullId)));
}

}  // namespace screen_share
}  // namespace project_b
