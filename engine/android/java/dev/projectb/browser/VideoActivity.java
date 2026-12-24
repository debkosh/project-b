package dev.projectb.browser;

import android.app.Activity;
import android.app.ActivityOptions;
import android.app.PendingIntent;
import android.app.PictureInPictureParams;
import android.app.RemoteAction;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.res.Configuration;
import android.graphics.Color;
import android.graphics.Rect;
import android.graphics.drawable.Icon;
import android.os.Build;
import android.os.Bundle;
import android.util.Log;
import android.util.Rational;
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
 * The small window a tab's video floats in, Android's own picture in picture
 * (docs/popout-video.md). The video is drawn by the engine (video_window_android.cc); this is
 * the window, and its buttons. Android draws its close and expand buttons, and drags it.
 */
@JNINamespace("project_b")
public final class VideoActivity extends Activity {
    private static final String TAG = "pb.video";
    private static final String PRESSED = "dev.projectb.browser.VIDEO_PRESSED";
    private static final String LAUNCHED = "launched";

    // What Pressed takes (video_window_android.cc has the same numbers).
    private static final int PLAY_PAUSE = 0;
    private static final int MUTE = 1;
    private static final int BACK_TO_TAB = 2;
    private static final int CLOSED = 3;

    private long nativeVideo;
    private ActivityWindowAndroid windowAndroid;
    private CompositorView view;
    private BroadcastReceiver presses;
    private Rational shape = new Rational(16, 9);
    private boolean stopped;
    private boolean playing = true;
    private boolean canPause;
    private boolean muted;

    static void appLeft(boolean left) {
        VideoActivityJni.get().appLeft(left);
    }

    @CalledByNative
    static void open(int width, int height, int x, int y, int w, int h) {
        Activity from = ApplicationStatus.getLastTrackedFocusedActivity();
        Context context = from != null ? from : ContextUtils.getApplicationContext();
        Intent intent = new Intent(context, VideoActivity.class);
        intent.putExtra("width", width);
        intent.putExtra("height", height);
        // Our own window opening isn't the person leaving the app.
        intent.addFlags(Intent.FLAG_ACTIVITY_NO_USER_ACTION);
        if (from == null) intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        Bundle options = null;
        if (Build.VERSION.SDK_INT >= 33 && from != null) {
            PictureInPictureParams.Builder params =
                    new PictureInPictureParams.Builder().setAspectRatio(shapeOf(width, height));
            if (w > 0 && h > 0) params.setSourceRectHint(new Rect(x, y, x + w, y + h));
            options = ActivityOptions.makeLaunchIntoPip(params.build()).toBundle();
            intent.putExtra(LAUNCHED, true);
        }
        Log.i(TAG, "open " + width + "x" + height + " from " + x + "," + y + " " + w + "x" + h);
        try {
            context.startActivity(intent, options);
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

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        // Android may bring the window back in a process with no engine, or no video.
        if (!BrowserWindow.running()) {
            finish();
            return;
        }
        shape = shapeOf(getIntent().getIntExtra("width", 0), getIntent().getIntExtra("height", 0));
        getWindow().getDecorView().setBackgroundColor(Color.BLACK);
        windowAndroid =
                new ActivityWindowAndroid(
                        this,
                        /* listenToActivityState= */ true,
                        IntentRequestTracker.createFromActivity(this),
                        /* insetObserver= */ null,
                        /* occlusionTrackingAllowed= */ true);
        nativeVideo = VideoActivityJni.get().attach(this, windowAndroid);
        Log.i(TAG, "created, video " + (nativeVideo != 0));
        if (nativeVideo == 0) {
            finish();
            return;
        }
        ThinWebViewConstraints constraints = new ThinWebViewConstraints();
        constraints.backgroundColor = Color.BLACK;
        view = CompositorViewFactory.create(this, windowAndroid, constraints);
        setContentView(view.getView());
        view.getView()
                .addOnLayoutChangeListener(
                        (v, left, top, right, bottom, a, b, c, d) -> {
                            if (nativeVideo == 0 || right <= left || bottom <= top) return;
                            Log.i(TAG, "size " + (right - left) + "x" + (bottom - top));
                            VideoActivityJni.get()
                                    .sizeChanged(nativeVideo, right - left, bottom - top);
                        });
        VideoActivityJni.get().viewCreated(nativeVideo, view);
        presses =
                new BroadcastReceiver() {
                    @Override
                    public void onReceive(Context context, Intent intent) {
                        press(intent.getIntExtra("what", -1));
                    }
                };
        ContextUtils.registerNonExportedBroadcastReceiver(this, presses, new IntentFilter(PRESSED));
        if (!getIntent().hasExtra(LAUNCHED)) {
            Log.i(TAG, "entered " + enterPictureInPictureMode(params()));
        } else {
            setPictureInPictureParams(params());
        }
    }

    private void press(int what) {
        Log.i(TAG, "press " + what);
        if (nativeVideo != 0) VideoActivityJni.get().pressed(nativeVideo, what);
    }

    @Override
    protected void onStart() {
        super.onStart();
        stopped = false;
    }

    // Closed, or the phone locked: the window goes and the video waits.
    @Override
    protected void onStop() {
        super.onStop();
        stopped = true;
        Log.i(TAG, "stopped");
        press(CLOSED);
    }

    // Expanded, when it isn't stopped: the video's tab comes back.
    @Override
    public void onPictureInPictureModeChanged(boolean in, Configuration config) {
        super.onPictureInPictureModeChanged(in, config);
        Log.i(TAG, "in picture in picture " + in + ", stopped " + stopped);
        if (in || stopped) return;
        startActivity(
                new Intent(this, BrowserActivity.class)
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_NO_USER_ACTION));
        press(BACK_TO_TAB);
    }

    @Override
    protected void onDestroy() {
        nativeVideo = 0;
        if (presses != null) unregisterReceiver(presses);
        if (view != null) view.destroy();
        if (windowAndroid != null) windowAndroid.destroy();
        super.onDestroy();
    }

    private PictureInPictureParams params() {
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
        return new PictureInPictureParams.Builder().setAspectRatio(shape).setActions(actions).build();
    }

    private RemoteAction action(int what, int icon, String title) {
        Intent intent = new Intent(PRESSED).setPackage(getPackageName()).putExtra("what", what);
        return new RemoteAction(
                Icon.createWithResource(this, icon),
                title,
                title,
                PendingIntent.getBroadcast(
                        this,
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
            getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        } else {
            getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        }
        if (!isFinishing() && !isDestroyed()) setPictureInPictureParams(params());
    }

    /** The engine has let the window go: it calls no more, and closes. */
    @CalledByNative
    void close() {
        nativeVideo = 0;
        finish();
    }

    @NativeMethods
    interface Natives {
        long attach(VideoActivity activity, ActivityWindowAndroid window);

        void viewCreated(long nativeVideoWindowAndroid, CompositorView view);

        void sizeChanged(long nativeVideoWindowAndroid, int width, int height);

        void pressed(long nativeVideoWindowAndroid, int what);

        void appLeft(boolean left);
    }
}
