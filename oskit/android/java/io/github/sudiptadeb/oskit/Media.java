package io.github.sudiptadeb.oskit;

import android.Manifest;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.location.LocationManager;
import android.net.Uri;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;

import java.util.ArrayList;
import java.util.List;

/**
 * The app's own camera, microphone and location permission (oskit/media): Android's runtime
 * permissions, CAMERA, RECORD_AUDIO and location's two, which the manifest declares. Go calls these through JNI; asking
 * hops to the main thread, and the answer goes back there.
 */
final class Media {
    /** The request code of Android's question about the camera, microphone and location. */
    static final int PERMISSION_REQUEST = 0x05c3;

    private static final Handler sMain = new Handler(Looper.getMainLooper());

    private Media() {}

    static native void answered(boolean camera, boolean microphone, boolean location);

    static native void returned();

    private static boolean granted(String permission) {
        return OsKit.activity().checkSelfPermission(permission)
                == PackageManager.PERMISSION_GRANTED;
    }

    /** The app may have the approximate position; the person may have let it have the precise too. */
    private static boolean located() {
        return granted(Manifest.permission.ACCESS_COARSE_LOCATION);
    }

    /** Whether Android lets the app use kind: 0 the camera, 1 the microphone, 2 location. */
    static boolean allowed(int kind) {
        if (kind == 2) return located() && !locationOff();
        return granted(kind == 0 ? Manifest.permission.CAMERA : Manifest.permission.RECORD_AUDIO);
    }

    /** Whether Location is off for the whole phone. */
    static boolean locationOff() {
        LocationManager manager =
                (LocationManager) OsKit.activity().getSystemService(Context.LOCATION_SERVICE);
        return manager == null || !manager.isLocationEnabled();
    }

    private static void answer() {
        answered(allowed(0), allowed(1), allowed(2));
    }

    /** Asks Android for the kinds not yet allowed; with none, or refused for good, it answers at once. */
    static void ask(boolean camera, boolean microphone, boolean location) {
        sMain.post(
                () -> {
                    List<String> asked = new ArrayList<>();
                    if (camera && !allowed(0)) asked.add(Manifest.permission.CAMERA);
                    if (microphone && !allowed(1)) asked.add(Manifest.permission.RECORD_AUDIO);
                    if (location && !located()) {
                        // Together, as Android wants them: the person picks approximate or precise.
                        asked.add(Manifest.permission.ACCESS_COARSE_LOCATION);
                        asked.add(Manifest.permission.ACCESS_FINE_LOCATION);
                    }
                    if (asked.isEmpty()) {
                        answer();
                        return;
                    }
                    OsKit.activity().requestPermissions(asked.toArray(new String[0]), PERMISSION_REQUEST);
                });
    }

    static void permissionAnswered() {
        sMain.post(Media::answer);
    }

    /**
     * Opens the app's details in Android's settings, where its permissions are; for location, while
     * that is off for the whole phone, Android's own page of it.
     */
    static void openSettings(int kind) {
        sMain.post(
                () -> {
                    Uri app = Uri.fromParts("package", OsKit.activity().getPackageName(), null);
                    OsKit.activity()
                            .startActivity(
                                    kind == 2 && locationOff()
                                            ? new Intent(Settings.ACTION_LOCATION_SOURCE_SETTINGS)
                                            : new Intent(
                                                    Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                                                    app));
                });
    }
}
