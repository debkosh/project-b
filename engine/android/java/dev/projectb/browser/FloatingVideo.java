package dev.projectb.browser;

import android.animation.ValueAnimator;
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
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.PixelFormat;
import android.graphics.Rect;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.Icon;
import android.os.Build;
import android.os.Bundle;
import android.os.PowerManager;
import android.os.Process;
import android.os.SystemClock;
import android.util.Rational;
import android.view.MotionEvent;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.view.ViewGroup;
import android.view.ViewConfiguration;
import android.view.WindowManager;
import android.view.accessibility.AccessibilityManager;
import android.view.accessibility.AccessibilityNodeInfo;
import android.widget.FrameLayout;
import android.widget.ImageButton;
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
 *
 * <p>And the video of a tab left for another, in a small view over the app's own pages (the same
 * doc, "Leaving a tab, on Android"). Leaving the app from there makes it Android's window too.
 */
@JNINamespace("project_b")
final class FloatingVideo {
    private static final String PRESSED = "dev.projectb.browser.VIDEO_PRESSED";
    // Longer than a page takes to hand its video over. One that never does would leave a small
    // window with our whole app in it.
    private static final int PAGE_ANSWERS_MS = 1500;
    // Android makes the small window up to 0.56 of the screen's width (Android 17).
    private static final double SMALL_WINDOW = 0.6;
    private static final double SMALL_WINDOW_AT_MOST = 0.56;
    // Coming back: Android grows the window, then the page fades from the black box it shows in
    // the video's place to its video. Ours stays over that place meanwhile.
    private static final int WINDOW_GROWS_MS = 500;
    private static final int PAGE_FADES_MS = 400;

    // The page's last picture stays until the next is on the screen, but no longer than this: it
    // before the page is asked for its video, then ours before the picture goes.
    private static final int STILL_SHOWS_MS = 100;
    private static final int VIDEO_DRAWS_MS = 2000;

    // The small view inside the app, in dp: its long edge, its room on each side, its corners.
    private static final int LONG_EDGE = 228;
    private static final int GAP = 16;
    private static final int ROUND = 16;
    private static final int PRESS = 48;
    private static final int HANDLE_WIDE = 28;
    private static final int HANDLE_HIGH = 72;
    private static final int BUTTONS_SHOW_MS = 3000;
    private static final int TO_CORNER_MS = 250;
    private static final int SCREEN_READER_MOVES_MS = 500;
    // Pushed this share of its width off the side, it stays there.
    private static final double TUCKS_AT = 0.4;

    // What pressed takes (video_window_android.cc has the same numbers).
    private static final int PLAY_PAUSE = 0;
    private static final int MUTE = 1;
    private static final int BACK_TO_TAB = 2;
    private static final int CLOSED = 3;
    private static final int SCREEN_OFF = 4;
    private static final int RETURNED = 5;

    // The video that floats if the person leaves now: its place in its page's view, and its own
    // size. Null for none.
    private static Rect sPlace;
    private static Rational sShape;
    // The last place there was, and when it ended: a tab just left had its video there.
    private static Rect sLeft;
    private static long sLeftAt;

    // The app's screen, while there is one.
    private static Activity sActivity;
    private static BrowserWindow sWindow;

    // The app is the small window, or on its way there.
    private static FloatingVideo sCurrent;
    // The video of a tab left for another, in a small view inside the app. It is sCurrent too
    // while the app is Android's small window.
    private static FloatingVideo sInside;
    // The app is back, and this one's video isn't in its page yet.
    private static FloatingVideo sReturning;

    private final Activity activity;
    private final BrowserWindow window;
    // Where the video is in the window until Android has shrunk it.
    private Rect from;
    // The part of the video's place in the page that shows, where it goes back to.
    private final Rect seen;
    private final BroadcastReceiver presses;
    private final boolean inside;
    // Inside the app: which side it rests at; pushed off that side; out of sight, as something
    // else has its room; and how far a finger has it.
    private boolean atLeft;
    private boolean tucked;
    private boolean hidden;
    // What it was last laid out for.
    private Rect room;
    private boolean dragging;
    private int dragX;
    private int dragY;
    // On its way from its place in the page: where it is by now.
    private ValueAnimator toCorner;
    private int pictureWide;
    private Rect onItsWay;
    private Buttons buttons;
    private View edge;
    private Handle handle;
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
        if (sPlace != null) {
            sLeft = sPlace;
            sLeftAt = SystemClock.uptimeMillis();
        }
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
        if (sInside != null) {
            sActivity.setPictureInPictureParams(sInside.paramsToLeave());
            return;
        }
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
        if (sCurrent != null || (sPlace == null && sInside == null)) return;
        if (opensOver(activity) || !allowed(activity)) return;
        if (sInside != null) {
            FloatingVideo inside = sInside;
            if (!androidStarts() && !activity.enterPictureInPictureMode(inside.params())) return;
            inside.leaveFromInside();
            return;
        }
        FloatingVideo left = new FloatingVideo(activity, window, false);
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

    // It has its video already, so only its place changes hands. One tucked away or hidden comes
    // out for it: Android lays our icon over a place off the screen.
    private void leaveFromInside() {
        sCurrent = this;
        stopMoving();
        frame.wholeWidth = window.getWidth();
        window.setLayoutParams(new FrameLayout.LayoutParams(window.getWidth(), window.getHeight()));
        dragging = false;
        dragX = dragY = 0;
        handle.setVisibility(View.GONE);
        edge.setVisibility(View.GONE);
        buttons.setVisibility(View.GONE);
        frame.requestLayout();
    }

    // The app is whole again, as it was left, with this in its place.
    private void backInside() {
        shrunk = false;
        window.setLayoutParams(whole());
        window.shrinkSurface(0, 0);
        roundCorners();
        edge.setVisibility(View.VISIBLE);
        buttons.setVisibility(View.VISIBLE);
        buttons.show(false);
        handle.setVisibility(tucked && !hidden ? View.VISIBLE : View.GONE);
        frame.requestLayout();
        window.postDelayed(
                () -> {
                    if (sCurrent == this) return;
                    frame.wholeWidth = 0;
                    room = null;
                    placed();
                },
                WINDOW_GROWS_MS);
    }

    private PictureInPictureParams paramsToLeave() {
        return new PictureInPictureParams.Builder()
                .setAutoEnterEnabled(true)
                .setAspectRatio(shape)
                .setSourceRectHint(hint(leavesFrom()))
                .build();
    }

    // Where Android shrinks from: the view, made a little larger than the small window will be, or
    // Android lays our icon over it (placeIn).
    private Rect leavesFrom() {
        Rect page = window.pagePlace();
        double ratio = shape.doubleValue();
        double least = SMALL_WINDOW_AT_MOST * Math.min(window.getWidth(), window.getHeight());
        int wide = (int) Math.max(from.width(), ratio > 1 ? least : least * ratio) + 2;
        int high = (int) Math.round(wide / ratio);
        Rect place = new Rect(0, 0, wide, high);
        place.offsetTo(from.centerX() - wide / 2, from.centerY() - high / 2);
        place.offsetTo(
                Math.max(page.left, Math.min(place.left, page.right - wide)),
                Math.max(page.top, Math.min(place.top, page.bottom - high)));
        return place;
    }

    private int dp(double dp) {
        return (int) Math.round(dp * activity.getResources().getDisplayMetrics().density);
    }

    /** At the foot of the room it has, by the side it was left at. */
    private Rect restPlace(Rect room) {
        float ratio = shape.floatValue();
        int wide = ratio >= 1 ? dp(LONG_EDGE) : Math.round(dp(LONG_EDGE) * ratio);
        int high = Math.round(wide / ratio);
        int left = atLeft ? room.left + dp(GAP) : room.right - dp(GAP) - wide;
        int top = room.bottom - dp(GAP) - high;
        return new Rect(left, top, left + wide, top + high);
    }

    // Where it is while the app is whole. Tucked away or hidden it is off the screen, with its
    // surface kept: it comes back at once.
    private Rect insidePlace() {
        if (onItsWay != null) return onItsWay;
        Rect place = new Rect(from);
        if ((tucked || hidden) && sCurrent != this) {
            place.offset(atLeft ? -place.right - dp(1) : window.getWidth() - place.left + dp(1), 0);
        }
        place.offset(dragX, dragY);
        return place;
    }

    // The window was laid out, or what covers its pages changed. After that layout.
    private static final Runnable sPlaceInside =
            () -> {
                if (sInside == null || sCurrent != null || sInside.dragging) return;
                if (!sWindow.roomForVideo().equals(sInside.room)) sInside.rest();
            };

    /** The room for a small view may have changed. */
    static void placed() {
        if (sInside == null || sWindow == null) return;
        sWindow.removeCallbacks(sPlaceInside);
        sWindow.post(sPlaceInside);
    }

    private void rest() {
        dragX = dragY = 0;
        room = window.roomForVideo();
        Rect place = restPlace(room.isEmpty() ? window.pagePlace() : room);
        hidden = room.isEmpty() || place.top < room.top + dp(GAP);
        if (!hidden || from.width() != place.width()) from = place;
        if (hidden || tucked) buttons.show(false);
        handle.setVisibility(tucked && !hidden ? View.VISIBLE : View.GONE);
        FrameLayout.LayoutParams at = (FrameLayout.LayoutParams) handle.getLayoutParams();
        at.leftMargin = atLeft ? 0 : window.getWidth() - dp(PRESS);
        at.topMargin = from.centerY() - dp(HANDLE_HIGH) / 2;
        handle.setLayoutParams(at);
        handle.invalidate();
        roundCorners();
        frame.requestLayout();
        tellAndroid();
    }

    // In pixels of the picture, which Android fits into the view and which keeps its size as the
    // phone is turned. Android's window has its own.
    private void roundCorners() {
        if (nativeSurface == 0) return;
        float round = shrunk ? 0 : (float) dp(ROUND) * pictureWide / from.width();
        FloatingVideoJni.get().roundCorners(nativeSurface, round);
    }

    // From its place in the page just left, when all of it showed there. With reduced motion, or
    // no such place, it is simply in its corner.
    private void goToCorner() {
        if (sLeft == null || SystemClock.uptimeMillis() - sLeftAt > 1000) return;
        if (hidden || !ValueAnimator.areAnimatorsEnabled()) return;
        Rect page = window.pagePlace();
        Rect start = new Rect(sLeft);
        start.offset(page.left, page.top);
        if (!page.contains(start)) return;
        onItsWay = start;
        toCorner = ValueAnimator.ofFloat(0, 1).setDuration(TO_CORNER_MS);
        toCorner.addUpdateListener(
                a -> {
                    float t = (float) a.getAnimatedValue();
                    onItsWay =
                            t >= 1 || hidden
                                    ? null
                                    : new Rect(
                                            between(start.left, from.left, t),
                                            between(start.top, from.top, t),
                                            between(start.right, from.right, t),
                                            between(start.bottom, from.bottom, t));
                    frame.requestLayout();
                });
    }

    private void stopMoving() {
        if (toCorner != null) toCorner.cancel();
        toCorner = null;
        onItsWay = null;
    }

    private static int between(int a, int b, float t) {
        return Math.round(a + (b - a) * t);
    }

    private void tuck(boolean on) {
        tucked = on;
        rest();
    }

    // What a screen reader was on has gone, and it would go to the first thing it finds. After its
    // own menu has closed, which picks a place too.
    private void screenReaderTo(View view) {
        view.postDelayed(
                () ->
                        view.performAccessibilityAction(
                                AccessibilityNodeInfo.ACTION_ACCESSIBILITY_FOCUS, null),
                SCREEN_READER_MOVES_MS);
    }

    private void toOtherSide() {
        atLeft = !atLeft;
        rest();
    }

    private void press(int what) {
        if (nativeVideo != 0) FloatingVideoJni.get().pressed(nativeVideo, what);
    }

    private void addButtons() {
        edge = new View(activity);
        GradientDrawable line = new GradientDrawable();
        line.setCornerRadius(dp(ROUND + 1));
        // Seen on a white page and on a dark one, whatever our own theme is.
        line.setStroke(dp(1), 0x80808080);
        edge.setBackground(line);
        edge.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
        frame.addView(edge, new FrameLayout.LayoutParams(0, 0));
        buttons = new Buttons();
        frame.addView(buttons, new FrameLayout.LayoutParams(0, 0));
        handle = new Handle();
        frame.addView(handle, new FrameLayout.LayoutParams(dp(PRESS), dp(HANDLE_HIGH)));
    }

    /**
     * Over the small view inside the app: a tap shows its buttons for a while, a finger drags it.
     * No two of them share a place to press: each has 48dp.
     */
    private final class Buttons extends ViewGroup {
        private final ImageButton close = button(R.drawable.video_close, "Close", CLOSED);
        private final ImageButton toTab = button(R.drawable.video_expand, "Go to tab", BACK_TO_TAB);
        private final ImageButton playPause = button(R.drawable.video_pause, "Pause", PLAY_PAUSE);
        private final ImageButton mute = button(R.drawable.video_sound, "Mute", MUTE);
        private final Runnable hide = () -> show(false);
        private final int slop = ViewConfiguration.get(activity).getScaledTouchSlop();
        private float downX;
        private float downY;
        private boolean shown;

        Buttons() {
            super(activity);
            GradientDrawable shade = new GradientDrawable();
            shade.setColor(0x99000000);
            shade.setCornerRadius(dp(ROUND));
            setBackground(shade);
            setContentDescription("Small video");
            setOnClickListener(v -> show(!shown));
            show(false);
        }

        private ImageButton button(int icon, String name, int what) {
            ImageButton button = new ImageButton(activity);
            button.setBackground(null);
            button.setScaleType(ImageView.ScaleType.CENTER);
            button.setImageResource(icon);
            button.setContentDescription(name);
            button.setOnClickListener(
                    v -> {
                        show(true);
                        press(what);
                    });
            addView(button);
            return button;
        }

        void show(boolean on) {
            shown = on;
            getBackground().setAlpha(on ? 255 : 0);
            for (int i = 0; i < getChildCount(); i++) {
                getChildAt(i).setVisibility(on ? View.VISIBLE : View.GONE);
            }
            says();
            removeCallbacks(hide);
            AccessibilityManager needs = activity.getSystemService(AccessibilityManager.class);
            // With TalkBack a finger finds a button before it presses it: they stay until the
            // view is tapped again. Else as long as the person asked Android for.
            if (on && !needs.isTouchExplorationEnabled()) {
                postDelayed(
                        hide,
                        needs.getRecommendedTimeoutMillis(
                                BUTTONS_SHOW_MS, AccessibilityManager.FLAG_CONTENT_CONTROLS));
            }
        }

        void says() {
            playPause.setImageResource(playing ? R.drawable.video_pause : R.drawable.video_play);
            playPause.setContentDescription(playing ? "Pause" : "Play");
            playPause.setVisibility(shown && canPause ? View.VISIBLE : View.GONE);
            mute.setImageResource(muted ? R.drawable.video_muted : R.drawable.video_sound);
            mute.setContentDescription(muted ? "Unmute" : "Mute");
            requestLayout();
        }

        @Override
        protected void onMeasure(int width, int height) {
            setMeasuredDimension(MeasureSpec.getSize(width), MeasureSpec.getSize(height));
            int press = MeasureSpec.makeMeasureSpec(dp(PRESS), MeasureSpec.EXACTLY);
            for (int i = 0; i < getChildCount(); i++) getChildAt(i).measure(press, press);
        }

        @Override
        protected void onLayout(boolean changed, int left, int top, int right, int bottom) {
            int wide = right - left;
            int high = bottom - top;
            int half = dp(PRESS) / 2;
            // Where Android's small window has them, further apart where that would be too close.
            int apart = Math.max(half, Math.round(wide * 0.12f));
            int row = Math.min(Math.round(high * 0.81f), high - half);
            int middle = Math.max(half, Math.min(high / 2, row - 2 * half));
            at(close, wide - half, half);
            at(toTab, wide / 2, middle);
            at(playPause, wide / 2 - apart, row);
            at(mute, canPause ? wide / 2 + apart : wide / 2, row);
        }

        private void at(View button, int x, int y) {
            int half = dp(PRESS) / 2;
            button.layout(x - half, y - half, x + half, y + half);
        }

        @Override
        public boolean onTouchEvent(MotionEvent event) {
            switch (event.getActionMasked()) {
                case MotionEvent.ACTION_DOWN:
                    stopMoving();
                    frame.requestLayout();
                    downX = event.getRawX();
                    downY = event.getRawY();
                    return true;
                case MotionEvent.ACTION_MOVE:
                    float x = event.getRawX() - downX;
                    float y = event.getRawY() - downY;
                    if (!dragging && Math.hypot(x, y) < slop) return true;
                    dragging = true;
                    dragX = Math.round(x);
                    dragY = Math.round(y);
                    frame.requestLayout();
                    return true;
                case MotionEvent.ACTION_UP:
                    if (dragging) {
                        drop();
                    } else {
                        performClick();
                    }
                    return true;
                case MotionEvent.ACTION_CANCEL:
                    dragging = false;
                    rest();
                    return true;
                default:
                    return super.onTouchEvent(event);
            }
        }

        private void drop() {
            Rect at = insidePlace();
            int off = Math.max(-at.left, at.right - window.getWidth());
            dragging = false;
            atLeft = at.centerX() < window.getWidth() / 2;
            tuck(off > at.width() * TUCKS_AT);
        }

        // What a finger does by dragging, for who can't.
        @Override
        public void onInitializeAccessibilityNodeInfo(AccessibilityNodeInfo info) {
            super.onInitializeAccessibilityNodeInfo(info);
            info.addAction(
                    new AccessibilityNodeInfo.AccessibilityAction(
                            R.id.video_other_side,
                            atLeft ? "Move to the right" : "Move to the left"));
            info.addAction(
                    new AccessibilityNodeInfo.AccessibilityAction(R.id.video_tuck, "Tuck away"));
        }

        @Override
        public boolean performAccessibilityAction(int action, Bundle arguments) {
            if (action == R.id.video_other_side) {
                toOtherSide();
                return true;
            }
            if (action == R.id.video_tuck) {
                tuck(true);
                screenReaderTo(handle);
                return true;
            }
            return super.performAccessibilityAction(action, arguments);
        }
    }

    /** What stays at the side of a small view tucked away there; a tap brings it back. */
    private final class Handle extends View {
        private final GradientDrawable shape = new GradientDrawable();
        private final Drawable arrow = activity.getDrawable(R.drawable.video_show);

        Handle() {
            super(activity);
            shape.setColor(Color.rgb(0x20, 0x24, 0x28));
            shape.setStroke(dp(1), 0x59ffffff);
            setContentDescription("Show video");
            setOnClickListener(
                    v -> {
                        tuck(false);
                        screenReaderTo(buttons);
                    });
        }

        // Its arrow points into the page, and its corners on that side are round.
        @Override
        protected void onDraw(Canvas canvas) {
            int wide = dp(HANDLE_WIDE);
            float round = dp(12);
            float left = atLeft ? 0 : round;
            float right = atLeft ? round : 0;
            shape.setCornerRadii(new float[] {left, left, right, right, right, right, left, left});
            canvas.save();
            canvas.translate(atLeft ? 0 : getWidth() - wide, 0);
            // Its line is off the screen on the outer side.
            shape.setBounds(atLeft ? -dp(1) : 0, 0, atLeft ? wide : wide + dp(1), getHeight());
            shape.draw(canvas);
            int half = dp(10);
            if (atLeft) canvas.scale(-1, 1, wide / 2f, 0);
            arrow.setBounds(
                    wide / 2 - half,
                    getHeight() / 2 - half,
                    wide / 2 + half,
                    getHeight() / 2 + half);
            arrow.draw(canvas);
            canvas.restore();
        }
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
        if (small && sCurrent == null && sInside != null) {
            sInside.leaveFromInside();
        } else if (small && sCurrent == null && sPlace != null) {
            new FloatingVideo(sActivity, sWindow, false).start();
        }
        if (sCurrent == null) return;
        if (small) {
            sCurrent.shrunk = true;
            if (sCurrent.inside) sCurrent.roundCorners();
            if (sCurrent.told) sCurrent.tellButtons();
            return;
        }
        end(stopped ? CLOSED : RETURNED);
    }

    /** The app's screen is in front, or gone. With no small window by now, Android made none. */
    static void neverSmall() {
        if (sCurrent != null && !sCurrent.shrunk) end(RETURNED);
    }

    /** Nobody sees the app: a small view inside it, with no window of Android's, waits. */
    static void stopped() {
        neverSmall();
        if (sInside != null && sCurrent == null) sInside.press(SCREEN_OFF);
    }

    // Closed when the activity is stopped, and the video waits. Else expanded, or the app opened:
    // it carries on in its page.
    private static void end(int how) {
        FloatingVideo was = sCurrent;
        sCurrent = null;
        if (was.inside) {
            was.backInside();
            if (how == CLOSED && was.nativeVideo != 0) {
                FloatingVideoJni.get().pressed(was.nativeVideo, CLOSED);
            }
            tellAndroid();
            return;
        }
        FloatingVideoJni.get().returned();
        was.window.shrinkSurface(0, 0);
        was.window.setLayoutParams(whole());
        if (was.nativeVideo != 0) {
            if (how == RETURNED && was.shrunk && sPlace != null && !was.seen.isEmpty()) {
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
                    if (nativeVideo != 0) FloatingVideoJni.get().pressed(nativeVideo, RETURNED);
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
            FloatingVideoJni.get().pressed(nativeVideo, RETURNED);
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
        private int wholeWidth = inside ? 0 : window.getWidth();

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
            boolean small = isSmall(wide);
            for (int i = 0; i < getChildCount(); i++) {
                // Ours no larger than the picture over it.
                boolean asSeen = shrunk || picture != null;
                if (getChildAt(i) == handle) continue;
                if (getChildAt(i) == edge) {
                    Rect round = new Rect(insidePlace());
                    round.inset(-dp(1), -dp(1));
                    put(edge, round);
                    continue;
                }
                put(
                        getChildAt(i),
                        small
                                ? new Rect(0, 0, wide, high)
                                : inside ? insidePlace() : asSeen ? seen : from);
            }
            super.onMeasure(width, height);
        }

        // The app's width isn't one for good under a small view, as the phone may be turned: it
        // counts from leaving the app until it is whole again (leaveFromInside, backInside).
        private boolean isSmall(int wide) {
            return wide < wholeWidth;
        }

        @Override
        protected void onSizeChanged(int width, int height, int oldWidth, int oldHeight) {
            super.onSizeChanged(width, height, oldWidth, oldHeight);
            // The app's own surface follows, after this layout.
            if (width > 0 && isSmall(width)) window.post(() -> shrinkSurface(width, height));
        }
    }

    private static FrameLayout.LayoutParams whole() {
        return new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT);
    }

    private FloatingVideo(Activity activity, BrowserWindow window, boolean inside) {
        this.activity = activity;
        this.window = window;
        this.inside = inside;
        from = inside ? restPlace(window.pagePlace()) : placeIn(window);
        seen = inside ? new Rect() : seenIn(window);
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
    private static boolean open(boolean inside) {
        if (inside) {
            if (sWindow == null || sCurrent != null) return false;
            sInside = new FloatingVideo(sActivity, sWindow, true);
            sInside.show();
            sInside.addButtons();
            sInside.rest();
            sInside.goToCorner();
            return true;
        }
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
        surface.getHolder().setFormat(inside ? PixelFormat.TRANSLUCENT : PixelFormat.OPAQUE);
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
        if (toCorner != null && !toCorner.isStarted()) toCorner.start();
    }

    // One size of picture, the window's width, that Android fits into the view: drawn anew at each
    // size of the view, two frames showed the old one, cropped.
    private void sizePicture() {
        int width = pictureWide = window.getWidth();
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
                .setSourceRectHint(hint(inside ? leavesFrom() : from))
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
            if (inside && handle != null && sCurrent != this) rest();
        }
        told = true;
        this.playing = playing;
        this.canPause = canPause;
        this.muted = muted;
        keepScreenOn(playing);
        // Not while Android shrinks the app: told anything new then, it laid our icon over the
        // video until it was done (Android 17).
        if (shrunk) tellButtons();
        if (buttons != null) buttons.says();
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
        if (sInside == this) {
            sInside = null;
            stopMoving();
            tellAndroid();
        }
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

        void roundCorners(long nativeVideoSurface, float radius);

        void onNextFrame(long nativeVideoSurface, @JniType("base::OnceClosure") Runnable drawn);

        void destroy(long nativeVideoSurface);

        void drawn(long nativeVideoWindowAndroid);

        void sizeChanged(long nativeVideoWindowAndroid, int width, int height);

        void showPart(
                long nativeVideoWindowAndroid, float left, float top, float width, float height);

        void pressed(long nativeVideoWindowAndroid, int what);
    }
}
