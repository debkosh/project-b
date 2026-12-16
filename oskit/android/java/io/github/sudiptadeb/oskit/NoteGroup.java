package io.github.sudiptadeb.oskit;

import android.app.Notification;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.service.notification.StatusBarNotification;

/**
 * Notes that belong together, as a site's or the finished downloads: from two, the shade shows
 * them as one, which opens into them. Android wants a summary note with each group, shown only
 * as that one, whose tap is the group's. Without it Android makes a bundle of its own, from 16 on
 * also of notes that name a group: a tap on that opens the app, says nothing of a note, and may
 * clear them all.
 */
public final class NoteGroup {
    private static final String SUMMARY = "oskit:group";

    private NoteGroup() {}

    /**
     * Shows group's summary, beside a note just shown with setGroup(group) on the same channel.
     * The summary makes no sound and, tapped, stays while a note of the group does.
     */
    public static void show(
            Context context, String group, String channel, int icon, String subtitle, PendingIntent tap) {
        context.getSystemService(NotificationManager.class)
                .notify(
                        SUMMARY + group,
                        0,
                        new Notification.Builder(context, channel)
                                .setSmallIcon(icon)
                                .setSubText(subtitle)
                                .setGroup(group)
                                .setGroupSummary(true)
                                .setGroupAlertBehavior(Notification.GROUP_ALERT_CHILDREN)
                                .setContentIntent(tap)
                                .build());
    }

    /** Takes the note away, and its group's summary with the last one. */
    public static void cancel(NotificationManager manager, String tag, int id) {
        manager.cancel(tag, id);
        gone(manager, tag, id);
    }

    /**
     * Takes away the summary of a group with no note left but this one, which has just gone: the
     * app took it away, or the person tapped it. Android 10 leaves the summary after a tap, an
     * empty row; after a swipe every version takes it.
     */
    public static void gone(NotificationManager manager, String tag, int id) {
        StatusBarNotification[] shown = manager.getActiveNotifications();
        for (StatusBarNotification summary : shown) {
            if (summary.getTag() == null || !summary.getTag().startsWith(SUMMARY)) continue;
            String group = summary.getNotification().getGroup();
            boolean left = false;
            for (StatusBarNotification n : shown) {
                // The one gone may still be listed.
                left |= in(group, n) && !(tag.equals(n.getTag()) && n.getId() == id);
            }
            if (!left) manager.cancel(summary.getTag(), summary.getId());
        }
    }

    /** The tag of group's note shown last, or null with none left. */
    static String newest(NotificationManager manager, String group) {
        StatusBarNotification newest = null;
        for (StatusBarNotification n : manager.getActiveNotifications()) {
            if (in(group, n) && (newest == null || n.getPostTime() > newest.getPostTime())) newest = n;
        }
        return newest == null ? null : newest.getTag();
    }

    private static boolean in(String group, StatusBarNotification n) {
        return group.equals(n.getNotification().getGroup())
                && (n.getNotification().flags & Notification.FLAG_GROUP_SUMMARY) == 0;
    }
}
