package dev.projectb.browser;

import android.Manifest;
import android.app.Activity;
import android.app.KeyguardManager;
import android.bluetooth.BluetoothAdapter;
import android.bluetooth.BluetoothManager;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.hardware.biometrics.BiometricManager;
import android.hardware.biometrics.BiometricPrompt;
import android.os.Build;
import android.os.CancellationSignal;
import android.os.Handler;
import android.os.Looper;
import android.util.SparseArray;

import com.google.zxing.client.android.Intents;
import com.journeyapps.barcodescanner.CaptureActivity;

import org.chromium.build.annotations.UsedByReflection;

/**
 * The Go core's door to Android, core/system's Android half (docs/layers.md): what Go asks of
 * Android itself, apart from the engine. go_table.c calls these through JNI from whichever of
 * Go's threads asks; whatever needs the activity hops to the main thread here. Each answer goes
 * back to Go on the main thread, always posted, so it comes after the call that asked has
 * returned.
 */
@UsedByReflection("go_table.c")
final class GoSystem {
    /**
     * What BrowserActivity hears back from the QR scanner's screen: a number no question of
     * oskit's has (0x05c1, 0x05c2).
     */
    static final int SCAN_REQUEST = 0x05d1;

    /** The same, for Android's question to turn Bluetooth on, and for its permission. */
    static final int BLUETOOTH_REQUEST = 0x05d2;

    static final int NEARBY_REQUEST = 0x05d3;

    // The scan Go waits on, by its number, 0 for none: the scanner is one screen.
    private static int sScan;

    private static final Handler sMain = new Handler(Looper.getMainLooper());

    // The one activity, which Go's managers live as long as. Set before Go starts.
    private static Activity sActivity;

    private GoSystem() {}

    static void attach(Activity activity) {
        sActivity = activity;
    }

    /** Whether the app's own screen is there, and with it the Go core. */
    static boolean attached() {
        return sActivity != null;
    }


    /** Settings' Relaunch: the app starts again once it has quit (BrowserActivity.onDestroy). */
    @UsedByReflection("go_table.c")
    static void relaunchAfterQuit() {
        BrowserActivity.relaunch = true;
    }

    /** Whether Battery Saver is on. Any thread. */
    @UsedByReflection("go_table.c")
    static boolean savingPower() {
        Activity activity = sActivity;
        android.os.PowerManager power = activity == null ? null : activity.getSystemService(android.os.PowerManager.class);
        return power != null && power.isPowerSaveMode();
    }

    /** What Android says of the app's processes that ended, for a crash report (ProcessEnds). */
    @UsedByReflection("go_table.c")
    static String processEnds() {
        return ProcessEnds.text();
    }

    // How a check of the person ended, as Go knows it (core/system's Verdict).
    private static final int VERIFIED = 0;
    private static final int DENIED = 1;
    private static final int NO_SCREEN_LOCK = 2;

    // The checks of the person Android has not answered, by Go's number. Main thread.
    private static final SparseArray<CancellationSignal> sChecks = new SparseArray<>();

    /**
     * Checks the person is the phone's owner, in Android's own sheet: a fingerprint, a face or
     * the screen lock. A phone with no screen lock has nothing to check with, and says so.
     */
    @UsedByReflection("go_table.c")
    @SuppressWarnings("deprecation") // setDeviceCredentialAllowed is Android 10's way.
    static void verifyPerson(int id, String title, String subtitle) {
        sMain.post(
                () -> {
                    if (!sActivity.getSystemService(KeyguardManager.class).isDeviceSecure()) {
                        personVerified(id, NO_SCREEN_LOCK);
                        return;
                    }
                    BiometricPrompt.Builder prompt =
                            new BiometricPrompt.Builder(sActivity)
                                    .setTitle(title)
                                    .setSubtitle(subtitle);
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                        prompt.setAllowedAuthenticators(
                                BiometricManager.Authenticators.BIOMETRIC_STRONG
                                        | BiometricManager.Authenticators.DEVICE_CREDENTIAL);
                    } else {
                        prompt.setDeviceCredentialAllowed(true);
                    }
                    CancellationSignal cancel = new CancellationSignal();
                    sChecks.put(id, cancel);
                    prompt.build()
                            .authenticate(
                                    cancel,
                                    sActivity.getMainExecutor(),
                                    new BiometricPrompt.AuthenticationCallback() {
                                        @Override
                                        public void onAuthenticationSucceeded(
                                                BiometricPrompt.AuthenticationResult result) {
                                            sChecks.remove(id);
                                            personVerified(id, VERIFIED);
                                        }

                                        // A failed try keeps the sheet up; an error ends it.
                                        @Override
                                        public void onAuthenticationError(
                                                int code, CharSequence words) {
                                            sChecks.remove(id);
                                            personVerified(id, DENIED);
                                        }
                                    });
                });
    }

    /** Takes the sheet of check id away. Go no longer waits for it. */
    @UsedByReflection("go_table.c")
    static void cancelPerson(int id) {
        sMain.post(
                () -> {
                    CancellationSignal cancel = sChecks.get(id);
                    if (cancel != null) {
                        sChecks.remove(id);
                        cancel.cancel();
                    }
                });
    }

    /**
     * Opens the QR scanner over the app, under prompt: ZXing's own screen
     * (engine/android/third_party/zxing), which asks for the camera the first time and reads
     * QR codes only. BrowserActivity hears how it ended.
     */
    @UsedByReflection("go_table.c")
    static void scanCode(int id, String prompt) {
        sMain.post(
                () -> {
                    if (sScan != 0) {
                        int waiting = sScan;
                        sScan = 0;
                        GoCore.codeScanned(waiting, "", false);
                    }
                    Intent scan = new Intent(sActivity, CaptureActivity.class);
                    scan.setAction(Intents.Scan.ACTION);
                    scan.putExtra(Intents.Scan.FORMATS, "QR_CODE");
                    scan.putExtra(Intents.Scan.PROMPT_MESSAGE, prompt);
                    scan.putExtra(Intents.Scan.BEEP_ENABLED, false);
                    scan.putExtra(Intents.Scan.ORIENTATION_LOCKED, false);
                    sScan = id;
                    try {
                        sActivity.startActivityForResult(scan, SCAN_REQUEST);
                    } catch (RuntimeException e) {
                        sScan = 0;
                        GoCore.codeScanned(id, "", false);
                    }
                });
    }

    /** Tells Go how the scanner ended: what it read, or that the person left it. */
    static void codeScanned(int resultCode, Intent data) {
        int id = sScan;
        sScan = 0;
        if (id == 0) {
            return;
        }
        String text = resultCode == Activity.RESULT_OK && data != null ? data.getStringExtra(Intents.Scan.RESULT) : null;
        sMain.post(() -> GoCore.codeScanned(id, text == null ? "" : text, text != null));
    }

    /** Opens the scanner for a code of any kind, in the app's look. */
    @UsedByReflection("go_table.c")
    static void scanCodes(String look) {
        sMain.post(() -> sActivity.startActivity(new Intent(sActivity, ScanActivity.class).putExtra(ScanActivity.LOOK, look)));
    }

    /** A press on what that scanner said, which has closed: Go's, once the app is in front. */
    static void codePressed(byte[] code, String action) {
        sMain.post(() -> GoCore.codePressed(code, action));
    }

    // How a question about Bluetooth ended, as Go knows it (core/system's Bluetooth).
    private static final int BLUETOOTH_ON = 0;
    private static final int BLUETOOTH_REFUSED = 1;
    private static final int BLUETOOTH_OFF = 2;
    private static final int BLUETOOTH_NONE = 3;

    // The question Go waits on, by its number, 0 for none.
    private static int sBluetooth;

    /**
     * Asks for what a Bluetooth signal needs: Android 12's Nearby devices, whose two
     * permissions are one question, and then Bluetooth on, in Android's own question.
     */
    @UsedByReflection("go_table.c")
    static void askBluetooth(int id) {
        sMain.post(
                () -> {
                    if (sBluetooth != 0) {
                        bluetoothAnswered(BLUETOOTH_OFF);
                    }
                    sBluetooth = id;
                    if (nearbyAllowed()) {
                        turnBluetoothOn();
                    } else {
                        sActivity.requestPermissions(
                                new String[] {Manifest.permission.BLUETOOTH_ADVERTISE, Manifest.permission.BLUETOOTH_CONNECT},
                                NEARBY_REQUEST);
                    }
                });
    }

    private static boolean nearbyAllowed() {
        return Build.VERSION.SDK_INT < Build.VERSION_CODES.S
                || (sActivity.checkSelfPermission(Manifest.permission.BLUETOOTH_ADVERTISE) == PackageManager.PERMISSION_GRANTED
                        && sActivity.checkSelfPermission(Manifest.permission.BLUETOOTH_CONNECT) == PackageManager.PERMISSION_GRANTED);
    }

    private static void turnBluetoothOn() {
        BluetoothAdapter adapter = sActivity.getSystemService(BluetoothManager.class).getAdapter();
        if (adapter == null) {
            bluetoothAnswered(BLUETOOTH_NONE);
        } else if (adapter.isEnabled()) {
            bluetoothAnswered(BLUETOOTH_ON);
        } else {
            sActivity.startActivityForResult(new Intent(BluetoothAdapter.ACTION_REQUEST_ENABLE), BLUETOOTH_REQUEST);
        }
    }

    /** The question about Nearby devices is answered. */
    static void nearbyAnswered() {
        if (sBluetooth == 0) {
            return;
        }
        if (nearbyAllowed()) {
            turnBluetoothOn();
        } else {
            bluetoothAnswered(BLUETOOTH_REFUSED);
        }
    }

    /** The question to turn Bluetooth on is answered. */
    static void bluetoothTurned(int resultCode) {
        bluetoothAnswered(resultCode == Activity.RESULT_OK ? BLUETOOTH_ON : BLUETOOTH_OFF);
    }

    private static void bluetoothAnswered(int answer) {
        int id = sBluetooth;
        sBluetooth = 0;
        if (id != 0) {
            sMain.post(() -> GoCore.bluetoothAnswered(id, answer));
        }
    }

    private static void personVerified(int id, int verdict) {
        sMain.post(() -> GoCore.personVerified(id, verdict));
    }

}
