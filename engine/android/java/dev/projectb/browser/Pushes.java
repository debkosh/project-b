package dev.projectb.browser;

import android.content.Context;
import android.os.Handler;
import android.os.Looper;
import android.os.Process;
import android.os.SystemClock;

import org.chromium.base.CommandLine;
import org.chromium.base.Log;
import org.chromium.base.PathUtils;
import org.chromium.base.library_loader.LibraryLoader;
import org.chromium.base.library_loader.LibraryProcessType;
import org.chromium.components.gcm_driver.GCMDriver;
import org.chromium.components.gcm_driver.GCMMessage;
import org.chromium.content_public.browser.BrowserStartupController;

import org.jni_zero.CalledByNative;
import org.jni_zero.JNINamespace;
import org.jni_zero.NativeMethods;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.List;
import java.util.concurrent.CountDownLatch;

import io.github.sudiptadeb.oskit.OsKit;

/**
 * Sites' pushes (docs/web-apps.md). With the app running, one goes straight to the engine. With it
 * shut, Go and content start with no window, the site's worker runs, and the app ends again,
 * unless the person opened it meanwhile: then the activity has it, and it ends as it always does.
 * Main thread.
 */
@JNINamespace("project_b")
final class Pushes {
    static final String TAG = "pb.push";
    // A worker that never ends is waited for no longer than this.
    private static final long LIMIT_MS = 25_000;
    // The worker's notification reaches Android by way of Go, some turns of the main thread after
    // the worker has ended.
    private static final long LAST_MS = 1_000;

    private static final Handler sMain = new Handler(Looper.getMainLooper());
    // Pushes waiting for Go to run, and those the engine has, oldest first.
    private static final List<GCMMessage> sWaiting = new ArrayList<>();
    private static final Deque<CountDownLatch> sRunning = new ArrayDeque<>();
    // Go was started, by the activity or here, and runs.
    private static boolean sStarted;
    private static boolean sGoRuns;
    // The app runs for pushes alone: no activity has come.
    private static boolean sAlone;

    private Pushes() {}

    /** The activity starts. Whether a push had started the app, so Go is not to be started again. */
    static boolean activityStarts() {
        boolean started = sStarted;
        sStarted = true;
        sAlone = false;
        return started;
    }

    /** Go runs: the pushes that came meanwhile go to the engine. */
    static void goRuns() {
        sGoRuns = true;
        if (!sWaiting.isEmpty()) PushesJni.get().listen();
    }

    /** The activity goes before it had its window, in an app a push started: Go stops if it runs. */
    static void stopUnopened() {
        if (sGoRuns) PushesJni.get().stop();
    }

    /** A push from Play services; done is counted down once it has been handled. */
    static void received(Context context, GCMMessage message, CountDownLatch done) {
        Log.i(TAG, "a push came: " + (sGoRuns ? "the app runs" : sStarted ? "the app is starting" : "the app starts for it"));
        sWaiting.add(message);
        sRunning.add(done);
        sMain.postDelayed(
                () -> {
                    if (!sRunning.remove(done)) return;
                    Log.w(TAG, "a push was given up on");
                    done.countDown();
                    idle();
                },
                LIMIT_MS);
        if (sGoRuns) {
            PushesJni.get().listen();
        } else if (!sStarted) {
            start(context);
        }
    }

    // BrowserActivity.onCreate's start, with no window.
    private static void start(Context context) {
        sStarted = true;
        sAlone = true;
        if (!CommandLine.isInitialized()) {
            CommandLine.init(null);
        }
        LibraryLoader.getInstance().ensureInitialized();
        OsKit.attach(context, BrowserActivity.class);
        String data = PathUtils.getDataDirectory();
        String[] added =
                GoCore.init(
                        new String[] {
                            "project_b", "--root=" + data, "--user-data-dir=" + data + "/profile", "--push"
                        });
        CommandLine.getInstance().appendSwitchesAndArguments(added);
        long goTable = GoCore.table();
        BrowserStartupController.getInstance()
                .startBrowserProcessesAsync(
                        LibraryProcessType.PROCESS_BROWSER,
                        /* startGpuProcess= */ false,
                        /* startMinimalBrowser= */ false,
                        /* singleProcess= */ false,
                        new BrowserStartupController.StartupCallback() {
                            @Override
                            public void onSuccess(BrowserStartupController.StartupMetrics metrics) {
                                // A site's worker asks whether it is online, as its page does.
                                BrowserActivity.watchNetworks();
                                PushesJni.get()
                                        .start(
                                                goTable,
                                                SystemClock.elapsedRealtime()
                                                        - Process.getStartElapsedRealtime());
                                goRuns();
                            }

                            @Override
                            public void onFailure() {
                                Log.e(TAG, "content didn't start for a push");
                                if (sAlone) System.exit(0);
                            }
                        });
    }

    // The engine has its subscriptions and listens.
    @CalledByNative
    private static void listening() {
        List<GCMMessage> messages = new ArrayList<>(sWaiting);
        sWaiting.clear();
        for (GCMMessage message : messages) GCMDriver.dispatchMessage(message);
    }

    // The engine is done with a push. It doesn't say which, so the oldest is let go: each
    // counts once, and the app ends only when none is left.
    @CalledByNative
    private static void handled() {
        CountDownLatch done = sRunning.poll();
        if (done == null) return;
        sMain.postDelayed(done::countDown, LAST_MS);
        idle();
    }

    private static void idle() {
        if (!sRunning.isEmpty() || !sAlone) return;
        sMain.postDelayed(
                () -> {
                    if (!sRunning.isEmpty() || !sAlone) return;
                    Log.i(TAG, "the app ends, done with its pushes");
                    if (sGoRuns) PushesJni.get().stop();
                    System.exit(0);
                },
                LAST_MS);
    }

    @NativeMethods
    interface Natives {
        void start(long goTable, long processAgeMs);

        void listen();

        void stop();
    }
}
