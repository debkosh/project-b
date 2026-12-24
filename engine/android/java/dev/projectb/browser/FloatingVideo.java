package dev.projectb.browser;

import android.app.Activity;
import android.app.PendingIntent;
import android.app.PictureInPictureParams;
import android.app.RemoteAction;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.graphics.Color;
import android.graphics.Rect;
import android.graphics.drawable.Icon;
import android.util.Log;
import android.util.Rational;
import android.view.SurfaceView;
import android.view.View;
import android.view.WindowManager;

import org.chromium.base.ApplicationStatus;
import org.chromium.base.ContextUtils;
import org.chromium.components.thinwebview.CompositorView;
import org.chromium.components.thinwebview.CompositorViewFactory;
import org.chromium.components.thinwebview.ThinWebViewConstraints;
import org.chromium.ui.base.ActivityWindowAndroid;
import org.chromium.ui.base.IntentRequestTracker;
import org.jni_zero.CalledByNative;
import org.jni_zero.JNINamespace;
import org.jni_zero.NativeMethods;

import java.util.ArrayList;
import java.util.List;

/**
 * A tab's video in Android's own small window (docs/popout-video.md), drawn by the engine
 * (video_window_android.cc), with its buttons. Two activities hold one: VideoActivity, for a
 * tab left, over the app; and BrowserActivity itself, for the app left, as Android opens no new
 * window for an app the person is leaving. Android draws the close and expand buttons.
 */
@JNINamespace("project_b")
final class FloatingVideo {
    static final String TAG = "pb.video";
    private static final String PRESSED = "dev.projectb.browser.VIDEO_PRESSED";

    // What pressed takes (video_window_android.cc has the same numbers).
    private static final int PLAY_PAUSE = 0;
    private static final int MUTE = 1;
    static final int BACK_TO_TAB = 2;
    static final int CLOSED = 3;

    // The app's own activity, while it is the small window or on its way there.
    static BrowserActivity left;

    private final Activity activity;
    private final Runnable gone;
    private final ActivityWindowAndroid windowAndroid;
    private final BroadcastReceiver presses;
    private CompositorView view;
    private long nativeVideo;
    private Rational shape = new Rational(16, 9);
    private boolean playing = true;
    private boolean canPause;
    private boolean muted;
    private Rect from;

    /** The person leaves the app, or is back: whether a video of the shown tab floats for it. */
    static boolean appLeft(boolean left) {
        return FloatingVideoJni.get().appLeft(left);
    }

    @CalledByNative
    static void open(int width, int height, int x, int y, int w, int h) {
        Log.i(TAG, "open " + width + "x" + height + " from " + x + "," + y + " " + w + "x" + h);
        if (left != null) {
            left.showVideo(x, y, w, h);
            return;
        }
        Activity from = ApplicationStatus.getLastTrackedFocusedActivity();
        Context context = from != null ? from : ContextUtils.getApplicationContext();
        Intent intent = new Intent(context, VideoActivity.class);
        // Our own window opening isn't the person leaving the app.
        intent.addFlags(Intent.FLAG_ACTIVITY_NO_USER_ACTION);
        if (from == null) intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        if (from instanceof BrowserActivity && w > 0 && h > 0) {
            int[] corner = ((BrowserActivity) from).corner();
            intent.setSourceBounds(
                    new Rect(corner[0] + x, corner[1] + y, corner[0] + x + w, corner[1] + y + h));
        }
        // Not ActivityOptions.makeLaunchIntoPip: there Android's expand only stops the window, as its
        // close does, and the two can't be told apart.
        try {
            context.startActivity(intent);
        } catch (RuntimeException e) {
            Log.w(TAG, "the window didn't open", e);
        }
    }

    // Android refuses a shape past 2.39 to 1, either way.
    private static Rational shapeOf(int width, int height) {
        if (width <= 0 || height <= 0) return new Rational(16, 9);
        double ratio = Math.max(1 / 2.39, Math.min(2.39, (double) width / height));
        return new Rational((int) Math.round(ratio * 1000), 1000);
    }

    /** gone runs when the engine lets the window go. */
    FloatingVideo(Activity activity, Runnable gone) {
        this.activity = activity;
        this.gone = gone;
        windowAndroid =
                new ActivityWindowAndroid(
                        activity,
                        /* listenToActivityState= */ true,
                        IntentRequestTracker.createFromActivity(activity),
                        /* insetObserver= */ null,
                        /* occlusionTrackingAllowed= */ true);
        presses =
                new BroadcastReceiver() {
                    @Override
                    public void onReceive(Context context, Intent intent) {
                        press(intent.getIntExtra("what", -1));
                    }
                };
        nativeVideo = FloatingVideoJni.get().attach(this, windowAndroid);
        Log.i(TAG, "attached, video " + (nativeVideo != 0));
        if (nativeVideo == 0) return;
        ContextUtils.registerNonExportedBroadcastReceiver(
                activity, presses, new IntentFilter(PRESSED));
        ThinWebViewConstraints constraints = new ThinWebViewConstraints();
        constraints.backgroundColor = Color.BLACK;
        view = CompositorViewFactory.create(activity, windowAndroid, constraints);
        // Over the app's own surface, when the app is the window.
        if (view.getView() instanceof SurfaceView) {
            ((SurfaceView) view.getView()).setZOrderMediaOverlay(true);
        }
        view.getView()
                .addOnLayoutChangeListener(
                        (v, l, t, r, b, ol, ot, or, ob) -> {
                            if (nativeVideo == 0 || r <= l || b <= t) return;
                            Log.i(TAG, "size " + (r - l) + "x" + (b - t));
                            FloatingVideoJni.get().sizeChanged(nativeVideo, r - l, b - t);
                        });
        FloatingVideoJni.get().viewCreated(nativeVideo, view);
    }

    /** The video, or null when it went back before its window came. */
    View view() {
        return view == null ? null : view.getView();
    }

    /** The video's place in the window, which Android shrinks into the small one. */
    void from(Rect place) {
        from = place;
    }

    void press(int what) {
        Log.i(TAG, "press " + what);
        if (nativeVideo != 0) FloatingVideoJni.get().pressed(nativeVideo, what);
    }

    void destroy() {
        nativeVideo = 0;
        if (view != null) {
            activity.unregisterReceiver(presses);
            view.destroy();
            view = null;
        }
        windowAndroid.destroy();
    }

    PictureInPictureParams params() {
        List<RemoteAction> actions = new ArrayList<>();
        if (canPause) {
            actions.add(
                    playing
                            ? action(PLAY_PAUSE, android.R.drawable.ic_media_pause, "Pause")
                            : action(PLAY_PAUSE, android.R.drawable.ic_media_play, "Play"));
        }
        // TRIAL: Android's own icons stand in for ours.
        actions.add(
                muted
                        ? action(MUTE, android.R.drawable.ic_lock_silent_mode, "Unmute")
                        : action(MUTE, android.R.drawable.ic_lock_silent_mode_off, "Mute"));
        return new PictureInPictureParams.Builder()
                .setAspectRatio(shape)
                .setSourceRectHint(from)
                .setActions(actions)
                .build();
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
    void update(int width, int height, boolean playing, boolean canPause, boolean muted) {
        shape = shapeOf(width, height);
        this.playing = playing;
        this.canPause = canPause;
        this.muted = muted;
        if (playing) {
            activity.getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        } else {
            activity.getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        }
        if (!activity.isFinishing() && !activity.isDestroyed()) {
            activity.setPictureInPictureParams(params());
        }
    }

    /** The engine has let the window go: it calls no more. */
    @CalledByNative
    void close() {
        nativeVideo = 0;
        activity.getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        gone.run();
    }

    @NativeMethods
    interface Natives {
        long attach(FloatingVideo video, ActivityWindowAndroid window);

        void viewCreated(long nativeVideoWindowAndroid, CompositorView view);

        void sizeChanged(long nativeVideoWindowAndroid, int width, int height);

        void pressed(long nativeVideoWindowAndroid, int what);

        boolean appLeft(boolean left);
    }
}
