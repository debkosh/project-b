package io.github.sudiptadeb.oskit;

import android.app.Activity;
import android.app.DownloadManager;
import android.app.role.RoleManager;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.database.Cursor;
import android.net.Uri;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.ParcelFileDescriptor;
import android.provider.BaseColumns;
import android.provider.Settings;
import android.util.Log;
import java.io.File;
import java.io.IOException;

/**
 * Opening what the app has in other apps, and links from them (oskit/open). Go calls these
 * through JNI from its own threads; whatever needs the activity hops to the main thread.
 */
public final class Open {
    /** The request code of Android's sheet asking to be the default browser. */
    static final int DEFAULT_BROWSER_REQUEST = 0x05c2;

    private static final String TAG = "oskit";
    private static final Handler sMain = new Handler(Looper.getMainLooper());

    private Open() {}

    static native void defaultBrowserAnswered(boolean isDefault);

    static native void opened(String url);

    /** The app's own icon was tapped: Go hears it only while the app runs. */
    static native void reopened();

    static native void linkOpened(long id, boolean opened);

    /**
     * Opens a file in the app the person picks for it, as Chromium opens a download: a
     * content:// address, such as a download's copy in the shared Downloads, is handed on with
     * the right to read it. A file only the app can read has no address another app may open.
     */
    public static void openFile(String path) {
        sMain.post(
                () -> {
                    Activity activity = OsKit.activity();
                    if (!path.startsWith("content://")) {
                        Log.w(TAG, "no content address to open for " + path);
                        return;
                    }
                    Uri uri = Uri.parse(path);
                    Intent view =
                            new Intent(Intent.ACTION_VIEW)
                                    .setDataAndType(uri, activity.getContentResolver().getType(uri))
                                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                    try {
                        activity.startActivity(Intent.createChooser(view, null));
                    } catch (Exception e) {
                        Log.w(TAG, "nothing opens " + path, e);
                    }
                });
    }

    /** Starts the app for a link that isn't the web's (oskit/open's OpenLink), answering with id. */
    static void openLink(long id, String link) {
        sMain.post(() -> linkOpened(id, startLink(link)));
    }

    /**
     * Starts the app for a link as Chrome hands one on: an intent: link is read by Android's own
     * parser, then stripped of a named component, a selector and its flags, and marked BROWSABLE,
     * so a page starts only what a link may start, and grants no file. Never this app, which
     * Android always shows the app, nor a file or content address. A web address goes only to an app that isn't a browser, which Android
     * 11 can say (FLAG_ACTIVITY_REQUIRE_NON_BROWSER); before it, to none. False when nothing
     * took it.
     */
    static boolean startLink(String link) {
        Activity activity = OsKit.activity();
        Intent intent = intentOf(link);
        if (intent == null) {
            return false;
        }
        String scheme = intent.getScheme() == null ? "" : intent.getScheme().toLowerCase();
        String own = activity.getPackageName();
        ResolveInfo only = activity.getPackageManager().resolveActivity(intent, PackageManager.MATCH_DEFAULT_ONLY);
        if (own.equals(intent.getPackage())
                || (only != null && own.equals(only.activityInfo.packageName))
                || scheme.equals("file")
                || scheme.equals("content")) {
            return false;
        }
        if (scheme.equals("http") || scheme.equals("https")) {
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) {
                return false;
            }
            intent.addFlags(Intent.FLAG_ACTIVITY_REQUIRE_NON_BROWSER);
        }
        try {
            activity.startActivity(intent);
            return true;
        } catch (Exception e) {
            Log.i(TAG, "no app opens the link");
            return false;
        }
    }

    /** A link as the intent startLink starts, stripped of what a link may not say; null for none. */
    private static Intent intentOf(String link) {
        Intent intent;
        try {
            intent =
                    link.regionMatches(true, 0, "intent:", 0, 7)
                            ? Intent.parseUri(link, Intent.URI_INTENT_SCHEME)
                            : new Intent(Intent.ACTION_VIEW, Uri.parse(link));
        } catch (Exception e) {
            Log.w(TAG, "not a link to open", e);
            return null;
        }
        intent.addCategory(Intent.CATEGORY_BROWSABLE);
        intent.setComponent(null);
        intent.setSelector(null);
        intent.setClipData(null);
        intent.setFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        return intent;
    }

    /**
     * The name of the app a link opens in; "" when it is the person's choice among several, or
     * can't be told; null when no app here takes it. An intent: link may have a way on
     * without its app, so none is never said of it.
     */
    public static String appName(String link) {
        Intent intent = intentOf(link);
        if (intent == null) {
            return null;
        }
        PackageManager packages = OsKit.activity().getPackageManager();
        ResolveInfo app = packages.resolveActivity(intent, PackageManager.MATCH_DEFAULT_ONLY);
        if (app == null) {
            return link.regionMatches(true, 0, "intent:", 0, 7) ? "" : null;
        }
        // Android's own list to choose from stands for several.
        if (app.activityInfo.packageName.equals("android")) {
            return "";
        }
        return app.loadLabel(packages).toString();
    }

    /** Opens Android's Date & time settings, for a clock that is wrong. */
    static void openDateSettings() {
        sMain.post(
                () -> {
                    try {
                        OsKit.activity().startActivity(new Intent(Settings.ACTION_DATE_SETTINGS));
                    } catch (Exception e) {
                        Log.w(TAG, "no date settings", e);
                    }
                });
    }

    /** Shows the phone's Downloads: Android has no file manager to select a file in. */
    static void reveal(String path) {
        sMain.post(
                () -> {
                    try {
                        OsKit.activity().startActivity(new Intent(DownloadManager.ACTION_VIEW_DOWNLOADS));
                    } catch (Exception e) {
                        Log.w(TAG, "no downloads app", e);
                    }
                });
    }

    /** Whether the app holds the browser role now. */
    /**
     * Whether a file the app saved is still there: 1, or 0 when it is gone. A content://
     * address is asked of its provider, whose row goes when the file is deleted in the Files
     * app or any other; a path is looked for in the file system. -1 when the provider won't
     * say, which Go counts as there.
     */
    static int exists(String path) {
        if (!path.startsWith("content://")) {
            return new File(path).exists() ? 1 : 0;
        }
        String[] id = {BaseColumns._ID};
        try (Cursor c = OsKit.activity().getContentResolver().query(Uri.parse(path), id, null, null, null)) {
            return c == null ? -1 : c.moveToFirst() ? 1 : 0;
        } catch (RuntimeException e) {
            Log.w(TAG, "can't tell whether " + path + " is there", e);
            return -1;
        }
    }

    /** A descriptor to read a content:// address with, which Go closes; -1 when it can't be opened. */
    static int read(String path) {
        try (ParcelFileDescriptor file =
                OsKit.activity().getContentResolver().openFileDescriptor(Uri.parse(path), "r")) {
            return file == null ? -1 : file.detachFd();
        } catch (IOException | RuntimeException e) {
            Log.w(TAG, "can't read " + path, e);
            return -1;
        }
    }

    static boolean isDefaultBrowser() {
        return OsKit.activity().getSystemService(RoleManager.class).isRoleHeld(RoleManager.ROLE_BROWSER);
    }

    /** Asks Android for the browser role: its own sheet asks the person. Held already, it answers at once. */
    static void askDefaultBrowser() {
        sMain.post(
                () -> {
                    RoleManager roles = OsKit.activity().getSystemService(RoleManager.class);
                    if (roles.isRoleHeld(RoleManager.ROLE_BROWSER)) {
                        defaultBrowserAnswered(true);
                        return;
                    }
                    OsKit.activity()
                            .startActivityForResult(
                                    roles.createRequestRoleIntent(RoleManager.ROLE_BROWSER),
                                    DEFAULT_BROWSER_REQUEST);
                });
    }

    /** The sheet has closed, answered or not. */
    static void sheetClosed() {
        sMain.post(() -> defaultBrowserAnswered(isDefaultBrowser()));
    }

    /**
     * A link another app sent, an ACTION_VIEW intent, or a tap on the app's own icon: true when it
     * was one, handed to Go.
     */
    static boolean onIntent(Intent intent) {
        if (Intent.ACTION_MAIN.equals(intent.getAction())
                && intent.hasCategory(Intent.CATEGORY_LAUNCHER)) {
            reopened();
            return true;
        }
        if (!Intent.ACTION_VIEW.equals(intent.getAction()) || intent.getDataString() == null) {
            return false;
        }
        opened(intent.getDataString());
        return true;
    }
}
