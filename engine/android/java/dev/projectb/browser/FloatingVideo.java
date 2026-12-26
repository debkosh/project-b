package dev.projectb.browser;

import android.app.Activity;
import android.app.ActivityManager;
import android.app.AppOpsManager;
import android.app.KeyguardManager;
import android.app.PendingIntent;
import android.app.PictureInPictureParams;
import android.app.RemoteAction;
import android.content.BroadcastReceiver;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.graphics.Bitmap;
import android.graphics.PixelFormat;
import android.graphics.Rect;
import android.graphics.drawable.Icon;
import android.os.Build;
import android.os.PowerManager;
import android.os.Process;
import android.util.Rational;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowManager;
import android.widget.FrameLayout;
import android.widget.ImageView;

import org.chromium.base.ContextUtils;
import org.chromium.ui.base.ActivityWindowAndroid;
import org.chromium.ui.base.IntentRequestTracker;
import org.jni_zero.CalledByNative;
import org.jni_zero.JNINamespace;
import org.jni_zero.JniType;
import org.jni_zero.NativeMethods;

import java.util.ArrayList;
import java.util.List;

/**
 * The app as Android's own small window, with the video that plays on its screen, from the person
 * leaving the app until they are back or close it (docs/popout-video.md, "Leaving the app").
 * The engine draws the video (video_window_android.cc); Android draws the close and expand
 * buttons, and ours beside them.
 */
@JNINamespace("project_b")
final class FloatingVideo {
    private static final String PRESSED = "dev.projectb.browser.VIDEO_PRESSED";
    // Longer than a page takes to hand its video over. One that never does would leave a small
    // window with our whole app in it.
    private static final int PAGE_ANSWERS_MS = 1500;
    // Android makes the small window up to 0.56 of the screen's width (Android 17).
    private static final double SMALL_WINDOW = 0.6;
    // Coming back: Android grows the window, then the page fades from the black box it shows in
    // the video's place to its video. Ours stays over that place meanwhile.
    private static final int WINDOW_GROWS_MS = 500;
    private static final int PAGE_FADES_MS = 400;

    // The page's last picture stays until the next is on the screen, but no longer than this: it
    // before the page is asked for its video, then ours before the picture goes.
    private static final int STILL_SHOWS_MS = 100;
    private static final int VIDEO_DRAWS_MS = 2000;

    // What pressed takes (video_window_android.cc has the same numbers).
    private static final int PLAY_PAUSE = 0;
    private static final int MUTE = 1;
    private static final int BACK_TO_TAB = 2;
    private static final int CLOSED = 3;
    private static final int SCREEN_OFF = 4;

    // The video that floats if the person leaves now: its place in its page's view, and its own
    // size. Null for none.
    private static Rect sPlace;
    private static Rational sShape;

    // The app's screen, while there is one.
    private static Activity sActivity;
    private static BrowserWindow sWindow;

    // The app is the small window, or on its way there.
    private static FloatingVideo sCurrent;
    // The app is back, and this one's video isn't in its page yet.
    private static FloatingVideo sReturning;

    private final Activity activity;
    private final BrowserWindow window;
    // Where the video is in the window until Android has shrunk it.
    private final Rect from;
    // The part of the video's place in the page that shows, where it goes back to.
    private final Rect seen;
    private final BroadcastReceiver presses;
    private ActivityWindowAndroid windowAndroid;
    private SurfaceView video;
    // What draws on it, until removeVideo.
    private long nativeSurface;
    private VideoFrame frame;
    private long nativeVideo;
    private boolean shrunk;
    private boolean asked;
    private boolean fades;
    private Rational shape = sShape;
    private boolean told;
    private boolean playing;
    private boolean canPause;
    private boolean muted;

    /** Go's choice of tab, and its page's answer: x, y, width, height, then the video's size. */
    @CalledByNative
    private static void setPlace(@JniType("std::vector<int32_t>") int[] place) {
        sPlace = null;
        if (place.length == 6) {
            sPlace = new Rect(place[0], place[1], place[0] + place[2], place[1] + place[3]);
            sShape = shapeOf(place[4], place[5]);
        } else if (sReturning != null) {
            // Another tab came to the front, as a link from another app does.
            sReturning.toPage();
        }
        tellAndroid();
    }

    /** The app's screen is there, or gone (null). */
    static void screen(Activity activity, BrowserWindow window) {
        sActivity = activity;
        sWindow = window;
        tellAndroid();
    }

    // From Android 12 the system starts the small window itself as the app is left, from what it
    // was told before: only so does the video shrink alone from its place. Asked as the app goes,
    // it had already begun to shrink the whole page into our icon.
    private static boolean androidStarts() {
        return Build.VERSION.SDK_INT >= Build.VERSION_CODES.S;
    }

    private static void tellAndroid() {
        if (!androidStarts() || sActivity == null || sCurrent != null) return;
        if (sActivity.isFinishing() || sActivity.isDestroyed()) return;
        PictureInPictureParams.Builder params =
                new PictureInPictureParams.Builder().setAutoEnterEnabled(sPlace != null);
        if (sPlace != null) params.setAspectRatio(sShape).setSourceRectHint(hint(placeIn(sWindow)));
        sActivity.setPictureInPictureParams(params.build());
    }

    // Android refuses a shape past 2.39 to 1, either way.
    private static Rational shapeOf(int width, int height) {
        if (width <= 0 || height <= 0) return new Rational(16, 9);
        double ratio = Math.max(1 / 2.39, Math.min(2.39, (double) width / height));
        return new Rational((int) Math.round(ratio * 1000), 1000);
    }

    /** The person leaves for Home or another app, or a screen of ours opens over the activity. */
    static void userLeaves(Activity activity, BrowserWindow window) {
        if (!androidStarts()) leaving(activity, window);
    }

    /**
     * Where Android starts the window itself this is the first we hear, as it begins to shrink:
     * our video lies over the page's by the time it is small. A screen going off pauses too.
     */
    static void paused(Activity activity, BrowserWindow window) {
        if (androidStarts()
                && activity.getSystemService(PowerManager.class).isInteractive()
                && !activity.getSystemService(KeyguardManager.class).isKeyguardLocked()) {
            leaving(activity, window);
        }
    }

    private static void leaving(Activity activity, BrowserWindow window) {
        if (sCurrent != null || sPlace == null || opensOver(activity) || !allowed(activity)) return;
        FloatingVideo left = new FloatingVideo(activity, window);
        if (!androidStarts() && !activity.enterPictureInPictureMode(left.params())) return;
        left.start();
    }

    /** Whether the phone has small windows, and the person lets us have one, in its settings. */
    private static boolean allowed(Activity activity) {
        return activity.getPackageManager()
                        .hasSystemFeature(PackageManager.FEATURE_PICTURE_IN_PICTURE)
                && activity.getSystemService(AppOpsManager.class)
                                .checkOpNoThrow(
                                        AppOpsManager.OPSTR_PICTURE_IN_PICTURE,
                                        Process.myUid(),
                                        activity.getPackageName())
                        == AppOpsManager.MODE_ALLOWED;
    }

    private void start() {
        if (sReturning != null) sReturning.toPage();
        FloatingVideo left = this;
        sCurrent = left;
        // The page keeps its size under the video, so nothing in it moves.
        window.setLayoutParams(new FrameLayout.LayoutParams(window.getWidth(), window.getHeight()));
        Rect page = window.pagePlace();
        if (!FloatingVideoJni.get()
                .floatVideo(
                        seen.left - page.left, seen.top - page.top, seen.width(), seen.height())) {
            left.giveUp();
            return;
        }
        window.postDelayed(
                () -> {
                    if (sCurrent == left && left.nativeVideo == 0) left.giveUp();
                },
                PAGE_ANSWERS_MS);
    }

    /**
     * Whether what opens is part of what the person does here: Android's share sheet, its question
     * about a permission, our code scanner. Each is on top of our own task by now; Home and
     * another app are tasks of their own.
     */
    private static boolean opensOver(Activity activity) {
        List<ActivityManager.AppTask> tasks =
                activity.getSystemService(ActivityManager.class).getAppTasks();
        for (ActivityManager.AppTask task : tasks) {
            ActivityManager.RecentTaskInfo info = task.getTaskInfo();
            ComponentName top = info.topActivity;
            if (info.taskId == activity.getTaskId()) {
                return top != null && !top.equals(activity.getComponentName());
            }
        }
        return false;
    }

    /** Android has shrunk the app into the small window, or takes it out again. */
    static void changed(boolean small, boolean stopped) {
        if (small && sCurrent == null && sPlace != null) {
            new FloatingVideo(sActivity, sWindow).start();
        }
        if (sCurrent == null) return;
        if (small) {
            sCurrent.shrunk = true;
            if (sCurrent.told) sCurrent.tellButtons();
            return;
        }
        end(stopped ? CLOSED : BACK_TO_TAB);
    }

    /** The app's screen is in front, or gone. With no small window by now, Android made none. */
    static void neverSmall() {
        if (sCurrent != null && !sCurrent.shrunk) end(BACK_TO_TAB);
    }

    // Closed when the activity is stopped, and the video waits. Else expanded, or the app opened:
    // it carries on in its page.
    private static void end(int how) {
        FloatingVideo was = sCurrent;
        sCurrent = null;
        FloatingVideoJni.get().returned();
        was.window.shrinkSurface(0, 0);
        was.window.setLayoutParams(whole());
        if (was.nativeVideo != 0) {
            if (how == BACK_TO_TAB && was.shrunk && sPlace != null && !was.seen.isEmpty()) {
                was.overPage();
            } else {
                FloatingVideoJni.get().pressed(was.nativeVideo, how);
            }
        } else if (was.video == null && was.frame != null) {
            // Back before the page gave its video.
            ((ViewGroup) was.frame.getParent()).removeView(was.frame);
        }
        tellAndroid();
    }

    // Over the video's place in the page, still playing, while the window grows.
    private void overPage() {
        sReturning = this;
        Rect all = pictureIn(window);
        FloatingVideoJni.get()
                .showPart(
                        nativeVideo,
                        (float) (seen.left - all.left) / all.width(),
                        (float) (seen.top - all.top) / all.height(),
                        (float) seen.width() / all.width(),
                        (float) seen.height() / all.height());
        window.postDelayed(
                () -> {
                    if (sReturning != this) return;
                    // The page has the video from here, and our last picture of it stays.
                    fades = true;
                    if (nativeVideo != 0) FloatingVideoJni.get().pressed(nativeVideo, BACK_TO_TAB);
                    window.postDelayed(this::toPage, PAGE_FADES_MS);
                },
                WINDOW_GROWS_MS);
    }

    // The page has the video, with nothing of ours over it.
    private void toPage() {
        if (sReturning != this) return;
        sReturning = null;
        fades = false;
        if (nativeVideo != 0) {
            FloatingVideoJni.get().pressed(nativeVideo, BACK_TO_TAB);
        } else {
            removeVideo();
        }
    }

    /**
     * Holds the video: where Android shrinks from while the window is whole, over all of the
     * window while it is small, and over what shows of its place in the page once it is back.
     * Decided as the window is laid out, so the two change in one frame.
     */
    private final class VideoFrame extends FrameLayout {
        private final int wholeWidth = window.getWidth();

        private View picture;

        VideoFrame() {
            super(activity);
            ((ViewGroup) window.getParent()).addView(this, whole());
        }

        void show(View video) {
            addView(video, 0, new LayoutParams(0, 0));
        }

        // The page's last picture of the video, over everything until ours is on the screen.
        void showStill(Bitmap still) {
            ImageView image = new ImageView(activity);
            image.setScaleType(ImageView.ScaleType.CENTER_CROP);
            image.setImageBitmap(still);
            picture = image;
            addView(picture, new LayoutParams(0, 0));
        }

        void dropStill() {
            if (picture != null) removeView(picture);
            picture = null;
        }

        private void put(View child, Rect place) {
            LayoutParams at = (LayoutParams) child.getLayoutParams();
            at.width = place.width();
            at.height = place.height();
            at.leftMargin = place.left;
            at.topMargin = place.top;
        }

        @Override
        protected void onMeasure(int width, int height) {
            int wide = MeasureSpec.getSize(width);
            int high = MeasureSpec.getSize(height);
            boolean small = wide < wholeWidth;
            for (int i = 0; i < getChildCount(); i++) {
                // Ours no larger than the picture over it.
                boolean asSeen = shrunk || picture != null;
                put(getChildAt(i), small ? new Rect(0, 0, wide, high) : asSeen ? seen : from);
            }
            super.onMeasure(width, height);
        }

        @Override
        protected void onSizeChanged(int width, int height, int oldWidth, int oldHeight) {
            super.onSizeChanged(width, height, oldWidth, oldHeight);
            // The app's own surface follows, after this layout.
            if (width > 0 && width < wholeWidth) window.post(() -> shrinkSurface(width, height));
        }
    }

    private static FrameLayout.LayoutParams whole() {
        return new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT);
    }

    private FloatingVideo(Activity activity, BrowserWindow window) {
        this.activity = activity;
        this.window = window;
        from = placeIn(window);
        seen = seenIn(window);
        presses =
                new BroadcastReceiver() {
                    @Override
                    public void onReceive(Context context, Intent intent) {
                        if (nativeVideo == 0) return;
                        // The video waits behind a dark screen, as one in its page does.
                        boolean dark = Intent.ACTION_SCREEN_OFF.equals(intent.getAction());
                        FloatingVideoJni.get()
                                .pressed(
                                        nativeVideo,
                                        dark ? SCREEN_OFF : intent.getIntExtra("what", -1));
                    }
                };
    }

    /**
     * Where Android shrinks from: the middle of what shows of the video, when the page crops it or
     * it is scrolled part of the way out, in the video's own shape. Android takes no other shape
     * and lays our icon over it, as it does for a place smaller than the small window, or off the
     * screen: a place that would be is made larger, and moved into the page's view.
     */
    private static Rect placeIn(BrowserWindow window) {
        Rect page = window.pagePlace();
        double ratio = sShape.doubleValue();
        Rect place = seenIn(window);
        if (place.isEmpty()) {
            place = new Rect(sPlace);
            place.offset(page.left, page.top);
        }
        double wide = Math.min(place.width(), place.height() * ratio);
        double least = SMALL_WINDOW * Math.min(page.width(), page.height());
        wide = Math.max(wide, ratio > 1 ? least : least * ratio);
        wide = Math.min(wide, Math.min(page.width(), page.height() * ratio));
        place.inset(
                (int) (place.width() - wide) / 2, (int) (place.height() - wide / ratio) / 2);
        place.offsetTo(
                Math.max(page.left, Math.min(place.left, page.right - place.width())),
                Math.max(page.top, Math.min(place.top, page.bottom - place.height())));
        return place;
    }

    /** What shows of the video's place in the page, in the window. Empty when it's scrolled out. */
    private static Rect seenIn(BrowserWindow window) {
        Rect page = window.pagePlace();
        Rect seen = new Rect(sPlace);
        seen.offset(page.left, page.top);
        return seen.intersect(page) ? seen : new Rect();
    }

    /** The whole picture in the window, of which the page shows its place alone. */
    private static Rect pictureIn(BrowserWindow window) {
        Rect page = window.pagePlace();
        Rect all = new Rect(sPlace);
        all.offset(page.left, page.top);
        double ratio = sShape.doubleValue();
        int wide = (int) Math.max(all.width(), Math.round(all.height() * ratio));
        int high = (int) Math.max(all.height(), Math.round(all.width() / ratio));
        all.inset((all.width() - wide) / 2, (all.height() - high) / 2);
        return all;
    }

    /**
     * The page's picture where its video is, before it is asked for the video: it stops drawing
     * it before ours is there.
     */
    @CalledByNative
    private static void setStill(Bitmap still) {
        FloatingVideo left = sCurrent;
        if (left == null) return;
        left.frame = left.new VideoFrame();
        left.frame.showStill(still);
        left.frame
                .getViewTreeObserver()
                .registerFrameCommitCallback(() -> left.window.post(left::askForVideo));
        left.window.postDelayed(left::askForVideo, STILL_SHOWS_MS);
    }

    private void askForVideo() {
        if (asked || sCurrent != this) return;
        asked = true;
        FloatingVideoJni.get().stillShown();
    }

    /** The page's video is ready for the window. False when the person is back already. */
    @CalledByNative
    private static boolean open() {
        if (sCurrent == null) return false;
        sCurrent.show();
        return true;
    }

    private void show() {
        windowAndroid =
                new ActivityWindowAndroid(
                        activity,
                        /* listenToActivityState= */ true,
                        IntentRequestTracker.createFromActivity(activity),
                        /* insetObserver= */ null,
                        /* occlusionTrackingAllowed= */ true);
        nativeVideo = FloatingVideoJni.get().attach(this, windowAndroid);
        IntentFilter heard = new IntentFilter(PRESSED);
        heard.addAction(Intent.ACTION_SCREEN_OFF);
        ContextUtils.registerNonExportedBroadcastReceiver(activity, presses, heard);
        nativeSurface = FloatingVideoJni.get().makeSurface(nativeVideo);
        video = surface();
        sizePicture();
        if (frame == null) frame = new VideoFrame();
        frame.show(video);
        // Until ours is on the screen: a new surface is a hole in the window before that.
        FloatingVideoJni.get().onNextFrame(nativeSurface, this::drawn);
        window.postDelayed(this::drawn, VIDEO_DRAWS_MS);
    }

    private SurfaceView surface() {
        SurfaceView surface = new SurfaceView(activity);
        // Over the app's own surface.
        surface.setZOrderMediaOverlay(true);
        // A SurfaceView defaults to 16 bits per pixel.
        surface.getHolder().setFormat(PixelFormat.OPAQUE);
        surface.getHolder()
                .addCallback(
                        new SurfaceHolder.Callback() {
                            @Override
                            public void surfaceCreated(SurfaceHolder holder) {}

                            @Override
                            public void surfaceChanged(
                                    SurfaceHolder holder, int format, int width, int height) {
                                if (nativeSurface == 0) return;
                                FloatingVideoJni.get()
                                        .surfaceChanged(
                                                nativeSurface,
                                                format,
                                                width,
                                                height,
                                                holder.getSurface());
                            }

                            @Override
                            public void surfaceDestroyed(SurfaceHolder holder) {
                                if (nativeSurface != 0) {
                                    FloatingVideoJni.get().surfaceDestroyed(nativeSurface);
                                }
                            }
                        });
        return surface;
    }

    private void drawn() {
        if (nativeVideo != 0) FloatingVideoJni.get().drawn(nativeVideo);
        frame.dropStill();
    }

    // One size of picture, the window's width, that Android fits into the view: drawn anew at each
    // size of the view, two frames showed the old one, cropped.
    private void sizePicture() {
        int width = window.getWidth();
        int height = Math.round(width / shape.floatValue());
        video.getHolder().setFixedSize(width, height);
        FloatingVideoJni.get().sizeChanged(nativeVideo, width, height);
    }

    // After the layout that found the size, and only while the window is still small.
    private void shrinkSurface(int width, int height) {
        if (sCurrent == this) window.shrinkSurface(width, height);
    }

    /** No video came for the window: the app goes behind, where the person sent it. */
    private void giveUp() {
        activity.moveTaskToBack(true);
    }

    private PictureInPictureParams params() {
        List<RemoteAction> actions = new ArrayList<>();
        if (told) {
            if (canPause) {
                actions.add(
                        playing
                                ? action(PLAY_PAUSE, R.drawable.video_pause, "Pause")
                                : action(PLAY_PAUSE, R.drawable.video_play, "Play"));
            }
            actions.add(
                    muted
                            ? action(MUTE, R.drawable.video_muted, "Unmute")
                            : action(MUTE, R.drawable.video_sound, "Mute"));
        }
        return new PictureInPictureParams.Builder()
                .setAspectRatio(shape)
                .setSourceRectHint(hint(from))
                .setActions(actions)
                .build();
    }

    // Android wants the place in the activity's own window.
    private static Rect hint(Rect place) {
        int[] at = new int[2];
        sWindow.getLocationInWindow(at);
        Rect hint = new Rect(place);
        hint.offset(at[0], at[1]);
        return hint;
    }

    private RemoteAction action(int what, int icon, String title) {
        Intent intent =
                new Intent(PRESSED).setPackage(activity.getPackageName()).putExtra("what", what);
        return new RemoteAction(
                Icon.createWithResource(activity, icon),
                title,
                title,
                PendingIntent.getBroadcast(
                        activity,
                        what,
                        intent,
                        PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT));
    }

    @CalledByNative
    private void update(int width, int height, boolean playing, boolean canPause, boolean muted) {
        if (width > 0 && height > 0 && !shape.equals(shapeOf(width, height))) {
            shape = shapeOf(width, height);
            // Null while the window is still being made: it then takes this shape.
            if (video != null) sizePicture();
        }
        told = true;
        this.playing = playing;
        this.canPause = canPause;
        this.muted = muted;
        keepScreenOn(playing);
        // Not while Android shrinks the app: told anything new then, it laid our icon over the
        // video until it was done (Android 17).
        if (shrunk) tellButtons();
    }

    private void tellButtons() {
        if (!activity.isFinishing() && !activity.isDestroyed()) {
            activity.setPictureInPictureParams(params());
        }
    }

    private void keepScreenOn(boolean on) {
        if (on) {
            activity.getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        } else {
            activity.getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        }
    }

    /** The engine has let the window go: it calls no more. */
    @CalledByNative
    private void close() {
        nativeVideo = 0;
        keepScreenOn(false);
        activity.unregisterReceiver(presses);
        if (!fades) removeVideo();
        // The page ended it, or its tab closed, with the window still small.
        if (sCurrent == this) giveUp();
    }

    private void removeVideo() {
        ((ViewGroup) frame.getParent()).removeView(frame);
        FloatingVideoJni.get().destroy(nativeSurface);
        nativeSurface = 0;
        windowAndroid.destroy();
        if (sReturning == this) sReturning = null;
    }

    @NativeMethods
    interface Natives {
        boolean floatVideo(int left, int top, int width, int height);

        void stillShown();

        void returned();

        long attach(FloatingVideo window, ActivityWindowAndroid windowAndroid);

        long makeSurface(long nativeVideoWindowAndroid);

        void surfaceChanged(
                long nativeVideoSurface, int format, int width, int height, Surface surface);

        void surfaceDestroyed(long nativeVideoSurface);

        void onNextFrame(long nativeVideoSurface, @JniType("base::OnceClosure") Runnable drawn);

        void destroy(long nativeVideoSurface);

        void drawn(long nativeVideoWindowAndroid);

        void sizeChanged(long nativeVideoWindowAndroid, int width, int height);

        void showPart(
                long nativeVideoWindowAndroid, float left, float top, float width, float height);

        void pressed(long nativeVideoWindowAndroid, int what);
    }
}
