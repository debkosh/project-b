package dev.projectb.browser;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;

import org.chromium.base.ApplicationStatus;
import org.chromium.base.ContextUtils;
import org.chromium.net.ConnectionType;
import org.chromium.net.NetworkChangeNotifier;
import org.chromium.net.RegistrationPolicyApplicationStatus;
import org.jni_zero.CalledByNative;
import org.jni_zero.JNINamespace;
import org.jni_zero.NativeMethods;

/**
 * What network the phone is on, as Android tells it: a network it says is lost is lost
 * (docs/daily-driver.md, "Its network goes"). Asked at that moment instead, Android 10 can still
 * name one that has just gone, and Chromium asks there: a download then tried again with no
 * network until it had no tries left, and a page went on believing it was online. The downloads
 * hear the network from here; the pages' own listener is Chromium's, asked again a moment after a
 * loss. Main thread.
 */
@JNINamespace("project_b")
final class Networks {
    // By then Android has settled, and names no network that is gone.
    private static final int ASK_AGAIN_MS = 1000;

    private static final Handler sMain = new Handler(Looper.getMainLooper());
    private static boolean sWatching;
    private static int sType = ConnectionType.CONNECTION_NONE;

    private Networks() {}

    /** Chromium's own rule, to listen while a window shows, which can also ask again. */
    private static final class Policy extends RegistrationPolicyApplicationStatus {
        private boolean destroyed;

        @Override
        protected void destroy() {
            destroyed = true;
            super.destroy();
        }

        void askAgain() {
            // Registered already, it only reads the state anew, and tells of a change.
            if (!destroyed && ApplicationStatus.hasVisibleActivities()) register();
        }
    }

    private static final Policy sPolicy = new Policy();

    /** Starts watching, once in the process, with native up. */
    static void watch() {
        if (sWatching) return;
        sWatching = true;
        NetworkChangeNotifier.init();
        NetworkChangeNotifier.setAutoDetectConnectivityState(sPolicy);
        ConnectivityManager manager = (ConnectivityManager)
                ContextUtils.getApplicationContext().getSystemService(Context.CONNECTIVITY_SERVICE);
        // What there is now, asked once with nothing changing; every change after it is told.
        sType = typeOf(manager.getNetworkCapabilities(manager.getActiveNetwork()));
        manager.registerDefaultNetworkCallback(new ConnectivityManager.NetworkCallback() {
            @Override
            public void onCapabilitiesChanged(Network network, NetworkCapabilities can) {
                changed(typeOf(can));
            }

            @Override
            public void onLost(Network network) {
                changed(ConnectionType.CONNECTION_NONE);
                // From Android 11 Chromium's listener takes a loss at its word too.
                if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) {
                    sMain.removeCallbacks(sAskAgain);
                    sMain.postDelayed(sAskAgain, ASK_AGAIN_MS);
                }
            }
        }, sMain);
    }

    private static final Runnable sAskAgain = sPolicy::askAgain;

    private static void changed(int type) {
        if (type == sType) return;
        sType = type;
        NetworksJni.get().changed(type);
    }

    // Mobile data of any speed is one kind here: what waits, waits for Wi-Fi or for any network.
    private static int typeOf(NetworkCapabilities can) {
        if (can == null) return ConnectionType.CONNECTION_NONE;
        if (can.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) return ConnectionType.CONNECTION_WIFI;
        if (can.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) return ConnectionType.CONNECTION_4G;
        if (can.hasTransport(NetworkCapabilities.TRANSPORT_BLUETOOTH)) return ConnectionType.CONNECTION_BLUETOOTH;
        // A cable, or a VPN that doesn't say what it goes over.
        return ConnectionType.CONNECTION_ETHERNET;
    }

    @CalledByNative
    private static int type() {
        return sType;
    }

    @NativeMethods
    interface Natives {
        void changed(int type);
    }
}
