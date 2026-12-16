package io.github.sudiptadeb.oskit;

import android.Manifest;
import android.app.Activity;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;

/**
 * The app's own notes in the shade (oskit/notify). Go calls these through JNI from its own
 * threads; each hops to the main thread. A tap comes back to the activity as an intent, which
 * OsKit.onIntent hands to Go.
 */
final class Notify {
    /** The request code of Android's question about notifications. */
    static final int PERMISSION_REQUEST = 0x05c1;

    private static final String CHANNEL = "oskit.notes";
    // Quiet notes, as a download's progress: no sound, and no peeking over the screen.
    private static final String QUIET = "oskit.quiet";
    private static final String TAP = "io.github.sudiptadeb.oskit.NOTE";
    private static final String EXTRA_ID = "oskit.id";
    private static final String EXTRA_ACTION = "oskit.action";
    private static final String EXTRA_GROUP = "oskit.group";

    private static final Handler sMain = new Handler(Looper.getMainLooper());

    private Notify() {}

    static native void clicked(String id, String action);

    static native void answered(boolean allowed);

    /** Whether the app may post notifications now: always before Android 13. */
    static boolean allowed() {
        Activity activity = OsKit.activity();
        return Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU
                || activity.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)
                        == PackageManager.PERMISSION_GRANTED;
    }

    /** Asks Android to let the app notify; allowed already, or before 13, it answers at once. */
    static void ask() {
        sMain.post(
                () -> {
                    if (allowed()) {
                        answered(true);
                        return;
                    }
                    OsKit.activity()
                            .requestPermissions(
                                    new String[] {Manifest.permission.POST_NOTIFICATIONS},
                                    PERMISSION_REQUEST);
                });
    }

    static void permissionAnswered() {
        sMain.post(() -> answered(allowed()));
    }

    private static NotificationManager manager() {
        Activity activity = OsKit.activity();
        NotificationManager manager = activity.getSystemService(NotificationManager.class);
        if (manager.getNotificationChannel(CHANNEL) == null) {
            manager.createNotificationChannel(
                    new NotificationChannel(
                            CHANNEL, "Notifications", NotificationManager.IMPORTANCE_DEFAULT));
        }
        if (manager.getNotificationChannel(QUIET) == null) {
            manager.createNotificationChannel(
                    new NotificationChannel(QUIET, "Progress", NotificationManager.IMPORTANCE_LOW));
        }
        return manager;
    }

    /** The intent a tap on note id, or on its button action, starts the activity with. */
    private static PendingIntent tap(String id, String action) {
        Activity activity = OsKit.activity();
        Intent intent =
                new Intent(activity, activity.getClass())
                        .setAction(TAP)
                        .putExtra(EXTRA_ID, id)
                        .putExtra(EXTRA_ACTION, action)
                        .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP);
        return PendingIntent.getActivity(
                activity,
                (id + "\n" + action).hashCode(),
                intent,
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
    }

    /** The intent a tap on group as one starts the activity with. */
    private static PendingIntent tapGroup(String group) {
        Activity activity = OsKit.activity();
        Intent intent =
                new Intent(activity, activity.getClass())
                        .setAction(TAP)
                        .putExtra(EXTRA_GROUP, group)
                        .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP);
        return PendingIntent.getActivity(
                activity,
                ("group\n" + group).hashCode(),
                intent,
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
    }

    static void show(
            String id,
            String group,
            String title,
            String subtitle,
            String body,
            String[] actionIds,
            String[] actionLabels,
            boolean ongoing,
            double progress,
            boolean quiet) {
        sMain.post(
                () -> {
                    Activity activity = OsKit.activity();
                    String channel = quiet ? QUIET : CHANNEL;
                    int icon =
                            ongoing
                                    ? android.R.drawable.stat_sys_download
                                    : android.R.drawable.ic_popup_reminder;
                    Notification.Builder b =
                            new Notification.Builder(activity, channel)
                                    .setSmallIcon(icon)
                                    .setContentTitle(title)
                                    .setContentText(body)
                                    .setSubText(subtitle)
                                    .setStyle(new Notification.BigTextStyle().bigText(body))
                                    .setContentIntent(tap(id, ""))
                                    .setOnlyAlertOnce(true)
                                    .setOngoing(ongoing)
                                    .setAutoCancel(!ongoing);
                    if (ongoing) {
                        b.setProgress(1000, progress < 0 ? 0 : (int) (progress * 1000), progress < 0);
                    }
                    for (int i = 0; i < actionIds.length; i++) {
                        b.addAction(
                                new Notification.Action.Builder(
                                                null, actionLabels[i], tap(id, actionIds[i]))
                                        .build());
                    }
                    if (!group.isEmpty()) b.setGroup(tag(group));
                    manager().notify(tag(id), 0, b.build());
                    if (!group.isEmpty()) {
                        NoteGroup.show(
                                activity, tag(group), channel, icon, subtitle, tapGroup(group));
                    }
                });
    }

    static void remove(String id) {
        sMain.post(() -> NoteGroup.cancel(manager(), tag(id), 0));
    }

    private static final String PREFIX = "oskit:";

    /** The tag a note is posted under: its id, apart from the app's own notifications. */
    private static String tag(String id) {
        return PREFIX + id;
    }

    static boolean onIntent(Intent intent) {
        if (intent == null || !TAP.equals(intent.getAction())) {
            return false;
        }
        String group = intent.getStringExtra(EXTRA_GROUP);
        if (group != null) {
            // Its newest note's tap, which Android didn't take away as it does a note tapped.
            String newest = NoteGroup.newest(manager(), tag(group));
            if (newest != null) {
                String note = newest.substring(PREFIX.length());
                remove(note);
                clicked(note, "");
            }
            return true;
        }
        String id = intent.getStringExtra(EXTRA_ID);
        String action = intent.getStringExtra(EXTRA_ACTION);
        // A button's tap leaves its note up, where the note's own tap takes it away.
        if (!action.isEmpty()) {
            remove(id);
        } else {
            NoteGroup.gone(manager(), tag(id), 0);
        }
        clicked(id, action);
        return true;
    }
}
