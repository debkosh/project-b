// A phone's floating video: Android's own small window (docs/popout-video.md). FloatingVideo
// is the window; this gives it the video's surface and takes its buttons' presses.

#include "project_b/engine/browser/video_window.h"

#include <memory>

#include "base/android/jni_android.h"
#include "base/memory/raw_ptr.h"
#include "cc/slim/surface_layer.h"
#include "components/thin_webview/compositor_view.h"
#include "components/viz/common/surfaces/surface_id.h"
#include "content/public/browser/overlay_window.h"
#include "content/public/browser/video_picture_in_picture_window_controller.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_observer.h"
#include "project_b/engine/android/jni_headers/FloatingVideo_jni.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/page_tab.h"
#include "ui/android/window_android.h"
#include "ui/android/window_android_compositor.h"
#include "ui/android/window_android_observer.h"

namespace project_b {
namespace {

using base::android::AttachCurrentThread;
using base::android::JavaRef;
using base::android::ScopedJavaLocalRef;

class VideoWindowAndroid;
// The window that floats, or that is on its way: one at a time.
VideoWindowAndroid* g_window = nullptr;

// What the activity reports (FloatingVideo.java has the same numbers).
enum Press { kPlayPause = 0, kMute = 1, kBackToTab = 2, kClosed = 3 };

class VideoWindowAndroid : public content::VideoOverlayWindow,
                           public content::WebContentsObserver,
                           public ui::WindowAndroidObserver {
 public:
  explicit VideoWindowAndroid(content::VideoPictureInPictureWindowController* controller)
      : content::WebContentsObserver(controller->GetWebContents()),
        controller_(controller),
        video_(cc::slim::SurfaceLayer::Create()) {
    video_->SetIsDrawable(true);
    video_->SetStretchContentToFillBounds(true);
    video_->SetBackgroundColor(SkColors::kBlack);
    g_window = this;
  }

  ~VideoWindowAndroid() override {
    if (g_window == this) {
      g_window = nullptr;
    }
    Detach();
  }

  // The activity is up: from here it is the window.
  void Attach(JNIEnv* env, const JavaRef<jobject>& activity, ui::WindowAndroid* window) {
    activity_.Reset(env, activity);
    window_ = window;
    window_->AddObserver(this);
    Tell();
  }

  // FloatingVideo's natives.
  void ViewCreated(JNIEnv* env, const JavaRef<jobject>& view) {
    thin_webview::android::CompositorView::FromJavaObject(view)->SetRootLayer(video_);
  }
  void SizeChanged(JNIEnv* env, int32_t width, int32_t height) {
    size_ = gfx::Size(width, height);
    video_->SetBounds(size_);
    // The page sizes the video it draws to the window.
    controller_->UpdateLayerBounds();
  }
  void Pressed(JNIEnv* env, int32_t what) {
    switch (what) {
      case kPlayPause:
        controller_->TogglePlayPause();
        break;
      case kMute:
        SetMute(!Muted());
        break;
      case kBackToTab:
        // Deletes this.
        controller_->CloseAndFocusInitiator();
        break;
      case kClosed:
        // Deletes this. Not the controller's Close, whose Hide would leave the video playing.
        Close();
        break;
    }
  }

  // content::VideoOverlayWindow:
  bool IsActive() const override { return false; }
  void Close() override {
    Detach();
    // Deletes this.
    controller_->OnWindowDestroyed(/*should_pause_video=*/true);
  }
  void ShowInactive() override {
    if (shown_) {
      return;
    }
    shown_ = true;
    const gfx::Rect& from = controller_->GetSourceBounds();
    Java_FloatingVideo_open(AttachCurrentThread(), natural_.width(), natural_.height(), from.x(),
                            from.y(), from.width(), from.height());
  }
  void Hide() override {
    Detach();
    // Deletes this.
    controller_->OnWindowDestroyed(/*should_pause_video=*/false);
  }
  bool IsVisible() const override { return true; }
  gfx::Rect GetBounds() override { return gfx::Rect(size_.IsEmpty() ? natural_ : size_); }
  void UpdateNaturalSize(const gfx::Size& size) override {
    natural_ = size;
    Tell();
  }
  void SetPlaybackState(PlaybackState state) override {
    playing_ = state == kPlaying;
    Tell();
  }
  void SetPlayPauseButtonVisibility(bool visible) override {
    can_pause_ = visible;
    Tell();
  }
  void SetMediaMuted(bool muted) override {
    video_muted_ = muted;
    Tell();
  }
  void SetSurfaceId(const viz::SurfaceId& surface_id) override {
    // The new sink first: Android needs it there before the old one goes.
    ui::WindowAndroidCompositor* sinks = window_ ? window_->GetCompositor() : nullptr;
    const viz::SurfaceId old = video_->surface_id();
    if (sinks && old.frame_sink_id() != surface_id.frame_sink_id()) {
      sinks->AddChildFrameSink(surface_id.frame_sink_id());
      if (old.is_valid()) {
        sinks->RemoveChildFrameSink(old.frame_sink_id());
      }
    }
    video_->SetSurfaceId(surface_id, cc::DeadlinePolicy::UseDefaultDeadline());
  }
  // Not drawn: the agreed window has no buttons for these.
  void SetSkipAdButtonVisibility(bool visible) override {}
  void SetNextTrackButtonVisibility(bool visible) override {}
  void SetPreviousTrackButtonVisibility(bool visible) override {}
  void SetHidePictureInPictureButtonVisibility(bool visible) override {}
  void SetMicrophoneMuted(bool muted) override {}
  void SetCameraState(bool turned_on) override {}
  void SetToggleMicrophoneButtonVisibility(bool visible) override {}
  void SetToggleCameraButtonVisibility(bool visible) override {}
  void SetHangUpButtonVisibility(bool visible) override {}
  void SetNextSlideButtonVisibility(bool visible) override {}
  void SetPreviousSlideButtonVisibility(bool visible) override {}
  void SetMediaPosition(const media_session::MediaPosition& position) override {}
  void SetSourceTitle(const std::u16string& title) override {}
  void SetFaviconImages(const std::vector<media_session::MediaImage>& images) override {}
  void SetPlaybackControlsVisibility(bool visible) override {}
  void SetImmersiveVideoOptions(const content::ImmersiveOptions& options) override {}

  // content::WebContentsObserver:
  void DidUpdateAudioMutingState(bool muted) override { Tell(); }

  // ui::WindowAndroidObserver:
  void OnRootWindowVisibilityChanged(bool visible) override {}
  void OnAttachCompositor() override {
    if (video_->surface_id().is_valid()) {
      window_->GetCompositor()->AddChildFrameSink(video_->surface_id().frame_sink_id());
    }
  }
  void OnDetachCompositor() override {
    if (video_->surface_id().is_valid()) {
      window_->GetCompositor()->RemoveChildFrameSink(video_->surface_id().frame_sink_id());
    }
  }
  void OnAnimate(base::TimeTicks frame_begin_time) override {}
  void OnActivityStopped() override {}
  void OnActivityStarted() override {}

 private:
  bool Muted() const {
    return video_muted_ || (web_contents() && web_contents()->IsAudioMuted());
  }
  // The button is the tab's own mute, as on the Mac.
  void SetMute(bool muted) {
    if (!muted && video_muted_) {
      controller_->RequestMute(false);
    }
    if (web_contents()) {
      web_contents()->SetAudioMuted(muted);
    }
  }

  void Tell() {
    if (activity_) {
      Java_FloatingVideo_update(AttachCurrentThread(), activity_, natural_.width(),
                                natural_.height(), playing_, can_pause_, Muted());
    }
  }

  // The activity goes, and calls no more. The window first: closing the app's own video frees it.
  void Detach() {
    if (window_) {
      window_->RemoveObserver(this);
      window_ = nullptr;
    }
    if (activity_) {
      ScopedJavaLocalRef<jobject> activity(activity_);
      activity_.Reset();
      Java_FloatingVideo_close(AttachCurrentThread(), activity);
    }
  }

  const raw_ptr<content::VideoPictureInPictureWindowController> controller_;
  scoped_refptr<cc::slim::SurfaceLayer> video_;
  base::android::ScopedJavaGlobalRef<jobject> activity_;
  raw_ptr<ui::WindowAndroid> window_ = nullptr;
  gfx::Size natural_;
  gfx::Size size_;
  bool shown_ = false;
  bool playing_ = true;
  bool can_pause_ = false;
  bool video_muted_ = false;
};

}  // namespace

std::unique_ptr<content::VideoOverlayWindow> CreateVideoWindow(
    content::VideoPictureInPictureWindowController* controller) {
  return std::make_unique<VideoWindowAndroid>(controller);
}

bool PointerOverVideoWindow() {
  return false;
}

// 0 when the video went back, or its tab closed, before the window came.
static int64_t JNI_FloatingVideo_Attach(JNIEnv* env,
                                        const JavaRef<jobject>& activity,
                                        const JavaRef<jobject>& jwindow) {
  if (g_window) {
    g_window->Attach(env, activity, ui::WindowAndroid::FromJavaWindowAndroid(jwindow));
  }
  return reinterpret_cast<intptr_t>(g_window);
}

// TRIAL: the app is left, or come back to. Go decides this in the real one.
static jboolean JNI_FloatingVideo_AppLeft(JNIEnv* env, jboolean left) {
  if (!Engine::Get()) {
    return false;
  }
  for (const auto& [id, tab] : Engine::Get()->tabs()) {
    content::WebContents* contents = tab->contents();
    if (contents->GetVisibility() != content::Visibility::VISIBLE) {
      continue;
    }
    if (!left) {
      tab->ReturnVideo();
    } else if (contents->IsCurrentlyAudible() && !contents->IsAudioMuted() &&
               !contents->HasPictureInPictureVideo()) {
      tab->FloatVideo();
      return true;
    }
  }
  return false;
}

}  // namespace project_b

DEFINE_JNI(FloatingVideo)
