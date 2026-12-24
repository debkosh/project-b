package dev.projectb.browser;

import android.app.Activity;
import android.app.PictureInPictureParams;
import android.content.Intent;
import android.content.res.Configuration;
import android.os.Bundle;
import android.util.Log;
import android.util.Rational;
import android.view.KeyEvent;
import android.view.ViewGroup;
import android.widget.FrameLayout;

import com.jakewharton.processphoenix.ProcessPhoenix;

import io.github.sudiptadeb.oskit.OsKit;

import org.chromium.base.CommandLine;
import org.chromium.base.PathUtils;
import org.chromium.base.library_loader.LibraryLoader;
import org.chromium.base.library_loader.LibraryProcessType;
import org.chromium.content_public.browser.BrowserStartupController;
import org.chromium.net.NetworkChangeNotifier;
import org.chromium.ui.base.ActivityWindowAndroid;
import org.chromium.ui.base.IntentRequestTracker;

/** The main process's one window. Go's managers live exactly as long as it does. */
public final class BrowserActivity extends Activity {
    private BrowserWindow window;
    // Hands the window the answers of what it asked other apps for, such as a file picked.
    private IntentRequestTracker intentRequests;
    private ActivityWindowAndroid windowAndroid;
    // Go listens: until then a tap on a download's notification waits here, by Go's id for it.
    private boolean started;
    private long pendingDownload = -1;
    // A push had started the app, with no window, before this activity came (Pushes).
    private boolean forPush;

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        if (BrowserWindow.running()) {
            reattach();
            return;
        }
        if (!CommandLine.isInitialized()) {
            CommandLine.init(null);
        }
        LibraryLoader.getInstance().ensureInitialized();
        // The Go core starts, then content, as main does on the Mac. Go's profile is the one
        // folder Android gives the app, named outright as the desktop's --user-data-dir does.
        // One process holds it, so the claim is always this copy's and Go never says quit:
        // added is never null here.
        // After a push's start Go has begun already, and opens its window for this activity.
        forPush = Pushes.activityStarts();
        GoSystem.attach(this);
        OsKit.attach(this);
        // A page's passkey requests are ours to answer (docs/passkeys.md).
        Passkeys.register();
        if (!forPush) {
            String data = PathUtils.getDataDirectory();
            String[] added =
                    GoCore.init(
                            new String[] {
                                "project_b", "--root=" + data, "--user-data-dir=" + data + "/profile"
                            });
            CommandLine.getInstance().appendSwitchesAndArguments(added);
        }

        intentRequests = IntentRequestTracker.createFromActivity(this);
        windowAndroid =
                new ActivityWindowAndroid(
                        this,
                        /* listenToActivityState= */ true,
                        intentRequests,
                        /* insetObserver= */ null,
                        /* occlusionTrackingAllowed= */ true);
        window = new BrowserWindow(this, windowAndroid);
        setContentView(window);

        // The same list the Mac app takes as --block, and its --skip-welcome.
        String blocked = getIntent().getStringExtra("block");
        boolean skipWelcome = getIntent().getBooleanExtra("skip-welcome", false);
        openDownload(getIntent());
        long goTable = GoCore.table();
        // A link from another app or a tap on a page's notification that started the app:
        // oskit keeps it for Go, which takes it once it starts. A Go that runs takes it at once,
        // so after a push's start it waits for the window.
        if (!forPush) OsKit.onIntent(getIntent());
        BrowserStartupController.getInstance()
                .startBrowserProcessesAsync(
                        LibraryProcessType.PROCESS_BROWSER,
                        /* startGpuProcess= */ true,
                        /* startMinimalBrowser= */ false,
                        /* singleProcess= */ false,
                        new BrowserStartupController.StartupCallback() {
                            @Override
                            public void onSuccess(
                                    BrowserStartupController.StartupMetrics metrics) {
                                // The push's own callback has run before this one.
                                if (forPush) {
                                    window.open();
                                    OsKit.onIntent(getIntent());
                                } else {
                                    watchNetworks();
                                    window.start(goTable, blocked == null ? "" : blocked, skipWelcome);
                                    Pushes.goRuns();
                                }
                                // What 0.3.9 and before kept of each download's shared copy,
                                // to Go once, now that it listens.
                                Downloads.reportKept();
                                started = true;
                                if (pendingDownload >= 0) {
                                    Downloads.opened(pendingDownload);
                                    pendingDownload = -1;
                                }
                            }

                            @Override
                            public void onFailure() {
                                finish();
                            }
                        });
    }

    /**
     * Android's networks are watched from here, with native up, as Chrome does: this tells
     * native what it finds. Turned on before native, the state read then, with Android still
     * holding back a background app's network, could stay: native refreshes it as it starts and
     * tells no one it changed.
     */
    static void watchNetworks() {
        NetworkChangeNotifier.init();
        NetworkChangeNotifier.setAutoDetectConnectivityState(true);
    }

    // The app ran on with no screen for a download, after the last activity went: Go and
    // content run already, so this activity takes the window over, its tabs as they were.
    private void reattach() {
        Downloads.whenNoneRunning(null);
        GoSystem.attach(this);
        OsKit.attach(this);
        intentRequests = IntentRequestTracker.createFromActivity(this);
        windowAndroid =
                new ActivityWindowAndroid(
                        this,
                        /* listenToActivityState= */ true,
                        intentRequests,
                        /* insetObserver= */ null,
                        /* occlusionTrackingAllowed= */ true);
        window = new BrowserWindow(this, windowAndroid);
        setContentView(window);
        window.attach();
        started = true;
        openDownload(getIntent());
        OsKit.onIntent(getIntent());
    }

    // A link from another app while the app runs: the activity is singleTask, so Android
    // brings it forward with the link here.
    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        openDownload(intent);
        if (forPush && !started) {
            setIntent(intent);
            return;
        }
        OsKit.onIntent(intent);
    }

    // A tap on a finished download's notification: Go opens it as the list's Open does.
    private void openDownload(Intent intent) {
        if (!Downloads.OPEN.equals(intent.getAction())) {
            return;
        }
        long id = intent.getLongExtra(Downloads.OPEN, -1);
        if (started) {
            Downloads.opened(id);
        } else {
            pendingDownload = id;
        }
    }

    // Back in front, as after Android's settings: a page waiting on the camera or microphone
    // the OS refused gets it if the person turned it on there (oskit/media).
    @Override
    protected void onResume() {
        super.onResume();
        OsKit.onResume();
    }

    @Override
    protected void onStart() {
        super.onStart();
        window.setActivityVisible(true);
        stopped = false;
    }

    // TRIAL: the person goes Home or to another app, not to a screen of our own nor the lock:
    // this activity becomes the small window, the video over all of it.
    private FloatingVideo video;
    private boolean stopped;
    // This activity is the small window, or on its way there. Android's own answer,
    // isInPictureInPictureMode, still said so as the person came back, and the app hid itself.
    private boolean small;
    // The window has shrunk: until then the video keeps its place and shape in the page.
    private boolean shrunk;

    @Override
    protected void onUserLeaveHint() {
        super.onUserLeaveHint();
        if (!started || small) return;
        FloatingVideo.left = this;
        boolean floats = FloatingVideo.appLeft(true);
        Log.i(FloatingVideo.TAG, "user leaves, floats " + floats);
        // The page keeps its size under the video, so nothing in it moves.
        if (floats) {
            window.setLayoutParams(
                    new FrameLayout.LayoutParams(window.getWidth(), window.getHeight()));
            floats =
                    enterPictureInPictureMode(
                            new PictureInPictureParams.Builder()
                                    .setAspectRatio(new Rational(16, 9))
                                    .build());
            small = floats;
            Log.i(FloatingVideo.TAG, "entered " + floats);
        }
        if (!floats) FloatingVideo.left = null;
    }

    /** Where the app's own views start on the screen. */
    int[] corner() {
        int[] at = new int[2];
        window.getLocationOnScreen(at);
        return at;
    }

    /** The video is ready for this window (FloatingVideo.open). */
    void showVideo(int x, int y, int w, int h) {
        video =
                new FloatingVideo(
                        this,
                        () -> {
                            Log.i(FloatingVideo.TAG, "the app's video is gone");
                            FloatingVideo was = video;
                            video = null;
                            if (was != null && was.view() != null) {
                                ((ViewGroup) window.getParent()).removeView(was.view());
                                was.destroy();
                            }
                            if (small) moveTaskToBack(true);
                        });
        if (video.view() != null) {
            // Where it is in the page until the window is small, then all of the window.
            FrameLayout.LayoutParams at =
                    new FrameLayout.LayoutParams(
                            FrameLayout.LayoutParams.MATCH_PARENT,
                            FrameLayout.LayoutParams.MATCH_PARENT);
            if (!shrunk && w > 0 && h > 0) {
                at = new FrameLayout.LayoutParams(w, h);
                at.leftMargin = x;
                at.topMargin = y;
            }
            ((ViewGroup) window.getParent()).addView(video.view(), at);
            setPictureInPictureParams(video.params());
        }
    }

    // Out of the small window: closed, when the activity is stopped, and the video waits; else
    // expanded, or the app opened, and it carries on in its page.
    @Override
    public void onPictureInPictureModeChanged(boolean in, Configuration config) {
        super.onPictureInPictureModeChanged(in, config);
        Log.i(FloatingVideo.TAG, "the app in picture in picture " + in + ", stopped " + stopped);
        shrunk = in;
        if (in) {
            if (video != null && video.view() != null) {
                video.view()
                        .setLayoutParams(
                                new FrameLayout.LayoutParams(
                                        FrameLayout.LayoutParams.MATCH_PARENT,
                                        FrameLayout.LayoutParams.MATCH_PARENT));
            }
            return;
        }
        small = false;
        FloatingVideo.left = null;
        window.setLayoutParams(
                new FrameLayout.LayoutParams(
                        FrameLayout.LayoutParams.MATCH_PARENT,
                        FrameLayout.LayoutParams.MATCH_PARENT));
        if (video != null) video.press(stopped ? FloatingVideo.CLOSED : FloatingVideo.BACK_TO_TAB);
    }

    @Override
    protected void onStop() {
        super.onStop();
        stopped = true;
        window.setActivityVisible(false);
    }

    // Android's sheet asking to be the default browser has been answered, or another app
    // the window asked, such as the file picker for a page's file input.
    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        intentRequests.onActivityResult(requestCode, resultCode, data);
        OsKit.onActivityResult(requestCode);
        if (requestCode == GoSystem.SCAN_REQUEST) {
            GoSystem.codeScanned(resultCode, data);
        } else if (requestCode == GoSystem.BLUETOOTH_REQUEST) {
            GoSystem.bluetoothTurned(resultCode);
        }
    }

    // Android's question about notifications has been answered, or one the window asked, such
    // as the camera a page's file input asks for before the picker opens.
    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] results) {
        super.onRequestPermissionsResult(requestCode, permissions, results);
        windowAndroid.handlePermissionResult(requestCode, permissions, results);
        OsKit.onRequestPermissionsResult(requestCode);
        if (requestCode == GoSystem.NEARBY_REQUEST) {
            GoSystem.nearbyAnswered();
        }
    }

    // The activity handles uiMode and fontScale itself, so a theme that follows the system
    // follows it here, and pages take a new font size without the activity starting again.
    @Override
    public void onConfigurationChanged(Configuration config) {
        super.onConfigurationChanged(config);
        window.applyTheme();
        window.applyFontScale();
    }

    /** Escape's press went to the shell, so its release does too. */
    private boolean escapeToShell;

    /**
     * Escape closes what the shell has open, as the back key does, with a hardware keyboard
     * (docs/large-screens.md). The page has the keys, so without this a sheet opened over it
     * never heard Escape. With nothing of the shell's open, Escape is the page's, as before.
     */
    @Override
    public boolean dispatchKeyEvent(KeyEvent event) {
        if (event.getKeyCode() == KeyEvent.KEYCODE_ESCAPE && event.hasNoModifiers()) {
            if (event.getAction() == KeyEvent.ACTION_DOWN && event.getRepeatCount() == 0) {
                escapeToShell = window.shellOpen();
            }
            if (escapeToShell) {
                if (event.getAction() == KeyEvent.ACTION_DOWN && event.getRepeatCount() == 0) {
                    window.backKey();
                }
                return true;
            }
        }
        return super.dispatchKeyEvent(event);
    }

    @Override
    public void onBackPressed() {
        if (!window.backKey()) {
            moveTaskToBack(true);
        }
    }

    // Set by Settings' Relaunch, from Go (GoSystem.relaunchAfterQuit), before it quits.
    static volatile boolean relaunch;

    // Go's state can't outlive the views it describes, so the process ends with the window.
    // After Settings' Relaunch, Android starts the app again: ProcessPhoenix's screen, in a
    // process of its own (:phoenix), ends this one, if it's still here, and opens the app's
    // launcher activity in a new task, as Chrome's restart does. Go has stopped by then, so
    // the profile is saved, and no program is started from Go, which Android 10 forbids it.
    //
    // But a download outlives the screen, as Chrome's does: swiping the app away from the
    // recent apps ended the process, and the download with it. While one runs, the activity
    // goes and the app runs on, its download service keeping it alive (DownloadService); Go's
    // window keeps its tabs with nothing on screen. Opening the app again attaches a new
    // activity to it (reattach); the last download's end, with no activity, stops Go and ends
    // the app as before (docs/daily-driver.md, Downloads).
    @Override
    protected void onDestroy() {
        if (!relaunch && started && Downloads.running()) {
            window.detach();
            windowAndroid.destroy();
            super.onDestroy();
            Downloads.whenNoneRunning(BrowserWindow::endWithoutScreen);
            return;
        }
        if (forPush && !started) Pushes.stopUnopened();
        window.stop();
        super.onDestroy();
        if (relaunch) ProcessPhoenix.triggerRebirth(getApplicationContext());
        System.exit(0);
    }
}
