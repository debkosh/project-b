package dev.projectb.browser;

import android.content.Context;
import android.os.Handler;
import android.os.Looper;

import com.google.android.gms.cloudmessaging.CloudMessage;
import com.google.android.gms.cloudmessaging.CloudMessagingReceiver;

import org.chromium.base.Log;
import org.chromium.components.gcm_driver.GCMMessage;

import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/**
 * A site's push, from Google Play services, which starts the app for it when it is shut. Google's
 * class tells Play services the message came, and calls onMessageReceive on a thread of its own
 * for each message. Android keeps the process going until that returns.
 */
public final class PushReceiver extends CloudMessagingReceiver {
    // Android allows a broadcast 10 seconds. What isn't done by then goes on without its cover.
    private static final long HOLD_MS = 9_000;

    @Override
    protected int onMessageReceive(Context context, CloudMessage received) {
        GCMMessage message;
        try {
            message = new GCMMessage(received.getFrom(), received.getIntent().getExtras());
        } catch (IllegalArgumentException e) {
            Log.w(Pushes.TAG, "a message that is no site's push: " + e);
            return 0;
        }
        CountDownLatch done = new CountDownLatch(1);
        new Handler(Looper.getMainLooper())
                .post(() -> Pushes.received(context.getApplicationContext(), message, done));
        try {
            if (!done.await(HOLD_MS, TimeUnit.MILLISECONDS)) {
                Log.w(Pushes.TAG, "a push goes on past the time Android holds the app for it");
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
        return 0;
    }
}
