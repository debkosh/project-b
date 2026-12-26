#ifndef PROJECT_B_ENGINE_BROWSER_VIDEO_WINDOW_H_
#define PROJECT_B_ENGINE_BROWSER_VIDEO_WINDOW_H_

#include <cstdint>
#include <memory>

namespace content {
class VideoOverlayWindow;
class VideoPictureInPictureWindowController;
}  // namespace content

namespace project_b {

// The small window a tab's video floats in, over every other (docs/popout-video.md). Content
// owns it, tells it the video's surface and its state, and takes its buttons' presses through
// controller, which outlives it.
std::unique_ptr<content::VideoOverlayWindow> CreateVideoWindow(
    content::VideoPictureInPictureWindowController* controller);

// A phone's (video_window_android.cc). SetLeaveVideo names the tab whose video floats if the
// person leaves the app now, 0 for none; AppLeft is while they have, with its video floating or
// on its way. FloatInside floats the video of a tab left for another in a small view inside the
// app, or puts it back; MayFloat is whether the tab's video is wanted in either.
void FloatInside(int64_t tab, bool on);
bool MayFloat(int64_t tab);
void SetLeaveVideo(int64_t tab);
bool AppLeft();

// Whether the pointer is over a floating video, with nothing over it there.
bool PointerOverVideoWindow();

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_VIDEO_WINDOW_H_
