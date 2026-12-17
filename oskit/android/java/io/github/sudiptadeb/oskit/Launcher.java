package io.github.sudiptadeb.oskit;

import android.content.Context;
import android.content.Intent;
import android.content.pm.ShortcutInfo;
import android.content.pm.ShortcutManager;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.drawable.Icon;
import android.os.Handler;
import android.os.Looper;

import java.util.List;

/**
 * Icons of the app's own on the Home screen, pinned shortcuts (oskit/launcher). Android asks the
 * person before it adds one, and no app can take one away: one whose entry is gone stays until
 * the person drags it off, greyed, and a tap on it shows Android's own words for that.
 */
final class Launcher {
    private static final String OPEN = "io.github.sudiptadeb.oskit.OPEN_ENTRY";
    private static final String EXTRA_ID = "id";

    private static final Handler sMain = new Handler(Looper.getMainLooper());

    private Launcher() {}

    private static ShortcutManager manager() {
        return OsKit.context().getSystemService(ShortcutManager.class);
    }

    /** Whether the Home screen in use takes icons from apps. */
    static boolean works() {
        ShortcutManager manager = manager();
        return manager != null && manager.isRequestPinShortcutSupported();
    }

    /** Asks for the entry's icon, or changes the one that is there. */
    static void set(String id, String name, String icon) {
        sMain.post(
                () -> {
                    try {
                        ShortcutInfo entry = entry(id, name, icon);
                        if (pinned(id)) {
                            manager().updateShortcuts(List.of(entry));
                        } else if (!manager().requestPinShortcut(entry, null)) {
                            failed("the Home screen takes no icon for " + id);
                        }
                    } catch (RuntimeException e) {
                        // Android refuses one while the app isn't in front.
                        failed("no icon for " + id + ": " + e);
                    }
                });
    }

    private static ShortcutInfo entry(String id, String name, String icon) {
        Context context = OsKit.context();
        ShortcutInfo.Builder b =
                new ShortcutInfo.Builder(context, id)
                        .setShortLabel(name)
                        .setIntent(
                                new Intent(context, OsKit.screen())
                                        .setAction(OPEN)
                                        .putExtra(EXTRA_ID, id));
        Bitmap picture = BitmapFactory.decodeFile(icon);
        if (picture == null) {
            failed("no picture at " + icon + " for " + id);
        } else {
            int size = manager().getIconMaxWidth();
            b.setIcon(Icon.createWithBitmap(Bitmap.createScaledBitmap(picture, size, size, true)));
        }
        return b.build();
    }

    private static boolean pinned(String id) {
        for (ShortcutInfo s : manager().getPinnedShortcuts()) {
            if (s.getId().equals(id)) return true;
        }
        return false;
    }

    /** The entry is gone, so its icon opens nothing. */
    static void remove(String id) {
        sMain.post(
                () -> {
                    try {
                        if (pinned(id)) manager().disableShortcuts(List.of(id));
                    } catch (RuntimeException e) {
                        failed("the icon of " + id + " still opens: " + e);
                    }
                });
    }

    /** A tap on an icon: true when intent was one, handed to Go. */
    static boolean onIntent(Intent intent) {
        if (!OPEN.equals(intent.getAction()) || intent.getStringExtra(EXTRA_ID) == null) {
            return false;
        }
        opened(intent.getStringExtra(EXTRA_ID));
        return true;
    }

    private static native void opened(String id);

    private static native void failed(String why);
}
