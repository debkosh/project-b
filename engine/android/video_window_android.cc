// A phone's floating video: Android's own small window, as the app is left (docs/popout-video.md).
// FloatingVideo is the window; this gives it the video's surface and takes its buttons' presses.

#include "project_b/engine/browser/video_window.h"

#include <memory>
#include <vector>

#include "base/android/callback_android.h"
#include "base/android/jni_android.h"
#include "base/android/jni_array.h"
#include "base/cancelable_callback.h"
#include "base/functional/bind.h"
#include "base/functional/callback.h"
#include "base/location.h"
#include "base/memory/raw_ptr.h"
#include "base/memory/weak_ptr.h"
#include "base/no_destructor.h"
#include "base/numerics/safe_conversions.h"
#include "base/task/sequenced_task_runner.h"
#include "base/timer/timer.h"
#include "base/types/expected.h"
#include "base/values.h"
#include "cc/slim/solid_color_layer.h"
#include "cc/slim/surface_layer.h"
#include "components/viz/common/frame_timing_details.h"
#include "components/viz/common/surfaces/surface_id.h"
#include "content/public/browser/android/compositor.h"
#include "content/public/browser/android/compositor_client.h"
#include "content/public/browser/overlay_window.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/render_widget_host_view.h"
#include "content/public/browser/video_picture_in_picture_window_controller.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_observer.h"
#include "project_b/engine/android/jni_headers/FloatingVideo_jni.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/page_tab.h"
#include "project_b/engine/common/worlds.h"
#include "ui/android/window_android.h"
#include "ui/android/window_android_compositor.h"
#include "ui/android/window_android_observer.h"
#include "ui/gfx/android/java_bitmap.h"
#include "ui/gfx/geometry/rounded_corners_f.h"
#include "ui/gfx/geometry/size_conversions.h"

namespace project_b {
namespace {

using base::android::AttachCurrentThread;
using base::android::JavaRef;
using base::android::ScopedJavaLocalRef;

class VideoWindowAndroid;
// The window that floats, or that is on its way: one at a time.
VideoWindowAndroid* g_window = nullptr;
// The tab whose video floats while the app is left, or 0.
int64_t g_left_tab = 0;
// The tab whose video floats inside the app, or is on its way, or 0.
int64_t g_inside_tab = 0;
// Android has shrunk the app in about a third of a second.
constexpr base::TimeDelta kStillWait = base::Milliseconds(150);
// Longer than a page takes to hand its video over to the view inside the app.
constexpr base::TimeDelta kPageAnswers = base::Milliseconds(1500);

// Where the page's one playing video is, in pixels of its view, and the video's own size: x, y,
// width, height, width, height. Null when there is no one video that floats, by Chromium's rules
// (docs/popout-video.md, "When a video floats"). The page's own picture in its box, without the
// black beside it, is what the small window grows from.
constexpr char16_t kPlace[] = uR"((() => {
  const playing = [...document.querySelectorAll('video, audio')].filter((m) => !m.paused && !m.ended && !m.muted && m.volume > 0);
  const [video] = playing;
  if (playing.length !== 1 || !video.videoWidth || video.disablePictureInPicture) return null;
  const box = video.getBoundingClientRect();
  if (box.width < 100 || box.height < 100) return null;
  let { width, height } = box;
  if (getComputedStyle(video).objectFit === 'contain') {
    const scale = Math.min(width / video.videoWidth, height / video.videoHeight);
    width = video.videoWidth * scale;
    height = video.videoHeight * scale;
  }
  const view = window.visualViewport;
  const px = devicePixelRatio * view.scale;
  return [(box.x + (box.width - width) / 2 - view.offsetLeft) * px, (box.y + (box.height - height) / 2 - view.offsetTop) * px,
    width * px, height * px, video.videoWidth, video.videoHeight];
})())";

// The tab whose video floats if the app is left. Android wants the video's place and shape as
// the app starts to shrink, before there is time to ask the page, so while the tab plays on
// screen its page is asked four times a second, and FloatingVideo keeps the last answer.
class LeaveVideo : public content::WebContentsObserver {
 public:
  static LeaveVideo& Get() {
    static base::NoDestructor<LeaveVideo> leave_video;
    return *leave_video;
  }

  int64_t tab() const { return tab_; }

  void Set(int64_t id) {
    PageTab* tab = Engine::Get()->tab(id);
    tab_ = tab ? id : 0;
    Observe(tab ? tab->contents() : nullptr);
    answers_.InvalidateWeakPtrs();
    Tell({});
    AskWhileSeen();
  }

  // content::WebContentsObserver:
  void OnVisibilityChanged(content::Visibility visibility) override { AskWhileSeen(); }
  void WebContentsDestroyed() override { Set(0); }

 private:
  void AskWhileSeen() {
    if (web_contents() && web_contents()->GetVisibility() == content::Visibility::VISIBLE) {
      Ask();
      timer_.Start(FROM_HERE, base::Milliseconds(250), this, &LeaveVideo::Ask);
    } else {
      timer_.Stop();
    }
  }

  void Ask() {
    content::RenderFrameHost* frame = web_contents()->GetPrimaryMainFrame();
    if (!frame->IsRenderFrameLive()) {
      Tell({});
      return;
    }
    frame->ExecuteJavaScriptInIsolatedWorld(
        kPlace, base::BindOnce(&LeaveVideo::Answered, answers_.GetWeakPtr()), kFormsWorld);
  }

  void Answered(base::Value answer) {
    std::vector<int> place;
    if (answer.is_list() && answer.GetList().size() == 6) {
      for (const base::Value& number : answer.GetList()) {
        place.push_back(
            base::ClampRound(number.is_double() || number.is_int() ? number.GetDouble() : 0));
      }
    }
    Tell(place);
  }

  // No numbers for no video.
  void Tell(const std::vector<int>& place) {
    if (place != told_) {
      told_ = place;
      Java_FloatingVideo_setPlace(AttachCurrentThread(), place);
    }
  }

  int64_t tab_ = 0;
  std::vector<int> told_;
  base::RepeatingTimer timer_;
  base::WeakPtrFactory<LeaveVideo> answers_{this};
};

// What the window reports (FloatingVideo.java has the same numbers).
enum Press {
  kPlayPause = 0,
  kMute = 1,
  kBackToTab = 2,
  kClosed = 3,
  kScreenOff = 4,
  kReturned = 5
};

// What draws the video on FloatingVideo's surface. Java's to delete: its last picture stays over the
// page a moment after the page has the video, and the window with it, has gone.
class VideoSurface : public content::CompositorClient {
 public:
  // clear: the page shows round its corners (RoundCorners).
  VideoSurface(ui::WindowAndroid* window, scoped_refptr<cc::slim::Layer> video, bool clear)
      : root_(cc::slim::SolidColorLayer::Create()) {
    root_->SetBackgroundColor(SkColors::kBlack);
    root_->SetIsDrawable(true);
    root_->AddChild(std::move(video));
    compositor_.reset(content::Compositor::Create(this, window));
    if (clear) {
      compositor_->SetRequiresAlphaChannel(true);
      compositor_->SetBackgroundColor(SK_ColorTRANSPARENT);
    }
    compositor_->SetRootLayer(root_);
  }

  // FloatingVideo's natives.
  void Destroy(JNIEnv* env) { delete this; }
  void SurfaceChanged(JNIEnv* env,
                      int32_t format,
                      int32_t width,
                      int32_t height,
                      const JavaRef<jobject>& surface) {
    if (format_ != format) {
      format_ = format;
      compositor_->SetSurface(surface, /*can_be_used_with_surface_control=*/true, nullptr);
    }
    const gfx::Size size(width, height);
    compositor_->SetWindowBounds(size);
    root_->SetBounds(size);
  }
  void SurfaceDestroyed(JNIEnv* env) {
    compositor_->PreserveChildSurfaceControls();
    compositor_->SetSurface(nullptr, false, nullptr);
    format_ = 0;
  }
  void RoundCorners(JNIEnv* env, float radius) {
    root_->SetRoundedCorner(gfx::RoundedCornersF(radius));
  }
  // Calls back once the next frame is on the screen.
  void OnNextFrame(JNIEnv* env, base::OnceClosure drawn) {
    compositor_->RequestSuccessfulPresentationTimeForNextFrame(base::BindOnce(
        [](base::OnceClosure drawn, const viz::FrameTimingDetails&) { std::move(drawn).Run(); },
        std::move(drawn)));
  }

 private:
  ~VideoSurface() override = default;

  scoped_refptr<cc::slim::SolidColorLayer> root_;
  std::unique_ptr<content::Compositor> compositor_;
  int32_t format_ = 0;
};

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
  int64_t MakeSurface(JNIEnv* env) {
    return reinterpret_cast<intptr_t>(new VideoSurface(window_, video_, inside_));
  }
  void Drawn(JNIEnv* env) { drawn_ = true; }
  void SizeChanged(JNIEnv* env, int32_t width, int32_t height) {
    size_ = gfx::Size(width, height);
    video_->SetBounds(size_);
    // The page sizes the video it draws to the window.
    controller_->UpdateLayerBounds();
  }
  // Only this part of the video shows, over all of the view, as its page crops it: in shares of
  // the video. The view keeps one size of picture, which Android stretches to it.
  void ShowPart(JNIEnv* env, float left, float top, float width, float height) {
    const float across = size_.width() / width;
    const float down = size_.height() / height;
    video_->SetBounds(gfx::ToRoundedSize(gfx::SizeF(across, down)));
    video_->SetPosition(gfx::PointF(-left * across, -top * down));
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
      case kReturned: {
        // The person is back in the app, which may be on another tab by now: a link in another
        // app brought it forward. The video goes on in its page, or in the view over that tab.
        PageTab* tab = Engine::Get()->tab(g_inside_tab);
        if (tab && tab->contents() == web_contents()) {
          base::SequencedTaskRunner::GetCurrentDefault()->PostTask(
              FROM_HERE, base::BindOnce(&FloatInside, g_inside_tab, true));
        }
        // Deletes this.
        Hide();
        break;
      }
      case kClosed:
        // Deletes this. Not the controller's Close, whose Hide would leave the video playing.
        Close();
        break;
      case kScreenOff:
        // Not a call or a live picture, which has no Play to go on with.
        if (can_pause_) {
          controller_->Pause();
        }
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
    inside_ = g_inside_tab != 0 && g_left_tab == 0;
    if (!Java_FloatingVideo_open(AttachCurrentThread(), inside_)) {
      // The person was back before the page answered: the video stays in it. Not from in here,
      // as content is showing this.
      base::SequencedTaskRunner::GetCurrentDefault()->PostTask(
          FROM_HERE, base::BindOnce(&VideoWindowAndroid::Hide, weak_.GetWeakPtr()));
    }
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
    // Our first frame waits for the video: after the usual four it would go out without, black.
    video_->SetSurfaceId(surface_id, drawn_ ? cc::DeadlinePolicy::UseDefaultDeadline()
                                            : cc::DeadlinePolicy::UseInfiniteDeadline());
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
    if (inside_) {
      inside_ = false;
      g_inside_tab = 0;
    }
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
  bool inside_ = false;
  bool drawn_ = false;
  bool playing_ = true;
  bool can_pause_ = false;
  bool video_muted_ = false;
  base::WeakPtrFactory<VideoWindowAndroid> weak_{this};
};

}  // namespace

std::unique_ptr<content::VideoOverlayWindow> CreateVideoWindow(
    content::VideoPictureInPictureWindowController* controller) {
  return std::make_unique<VideoWindowAndroid>(controller);
}

bool PointerOverVideoWindow() {
  return false;
}

void SetLeaveVideo(int64_t tab) {
  LeaveVideo::Get().Set(tab);
}

bool AppLeft() {
  return g_left_tab != 0;
}

void FloatInside(int64_t id, bool on) {
  PageTab* tab = Engine::Get()->tab(id);
  if (!on) {
    if (tab) {
      tab->ReturnVideo();
    }
    return;
  }
  // One at a time: the last to float wins.
  if (PageTab* other = Engine::Get()->tab(g_inside_tab); other && g_inside_tab != id) {
    other->ReturnVideo();
  }
  g_inside_tab = tab ? id : 0;
  if (tab) {
    tab->FloatVideo();
    // A page that hands none over may not float one by itself later.
    base::SequencedTaskRunner::GetCurrentDefault()->PostDelayedTask(
        FROM_HERE, base::BindOnce([](int64_t id) {
          if (g_inside_tab == id && !g_window) {
            g_inside_tab = 0;
          }
        }, id),
        kPageAnswers);
  }
}

bool MayFloat(int64_t tab) {
  return tab == g_left_tab || tab == g_inside_tab;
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

// The page's picture is on the screen, or there is none: the video itself. The person may be back
// already.
static void JNI_FloatingVideo_StillShown(JNIEnv* env) {
  if (PageTab* tab = Engine::Get()->tab(g_left_tab)) {
    tab->FloatVideo();
  }
}

static void PutStill(const content::CopyFromSurfaceResult& still) {
  JNIEnv* env = AttachCurrentThread();
  if (still.has_value() && !still->bitmap.drawsNothing()) {
    // Answers with StillShown.
    Java_FloatingVideo_setStill(env, gfx::ConvertToJavaBitmap(still->bitmap));
  } else {
    JNI_FloatingVideo_StillShown(env);
  }
}

// The app was left and Android made it the small window: its video floats into it, after a picture
// of its place in the page, given in pixels of the view, or none if that takes too long. False
// when the tab named has gone.
static jboolean JNI_FloatingVideo_FloatVideo(JNIEnv* env,
                                             int32_t left,
                                             int32_t top,
                                             int32_t width,
                                             int32_t height) {
  const int64_t id = LeaveVideo::Get().tab();
  PageTab* tab = Engine::Get()->tab(id);
  g_left_tab = tab ? id : 0;
  if (!tab) {
    return false;
  }
  content::RenderWidgetHostView* view = tab->contents()->GetRenderWidgetHostView();
  if (!view || width <= 0 || height <= 0) {
    tab->FloatVideo();
    return true;
  }
  // With the picture or when the wait is over, whichever is first: that cancels the other. Counted
  // here, as the copy's own limit is kept by the process that draws, which may stand still.
  static base::NoDestructor<base::CancelableOnceCallback<void(const content::CopyFromSurfaceResult&)>>
      asks;
  asks->Reset(base::BindOnce(&PutStill));
  // The wait first: the copy may answer at once.
  base::SequencedTaskRunner::GetCurrentDefault()->PostDelayedTask(
      FROM_HERE,
      base::BindOnce(asks->callback(),
                     base::unexpected(content::CopyFromSurfaceError::kTimeout)),
      kStillWait);
  view->CopyFromSurface(gfx::Rect(left, top, width, height), gfx::Size(), kStillWait,
                        asks->callback());
  return true;
}

// The app is a whole window again, or has gone behind others with no video.
static void JNI_FloatingVideo_Returned(JNIEnv* env) {
  g_left_tab = 0;
}

}  // namespace project_b

DEFINE_JNI(FloatingVideo)
