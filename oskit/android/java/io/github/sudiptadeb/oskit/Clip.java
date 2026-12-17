package io.github.sudiptadeb.oskit;

import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ClipboardManager;
import android.content.Context;
import android.net.Uri;
import android.os.Handler;
import android.os.Looper;
import android.os.PersistableBundle;
import java.nio.charset.StandardCharsets;

/** The clipboard (oskit/clip). Go calls it through JNI from its own threads. */
final class Clip {
    // ClipDescription.EXTRA_IS_SENSITIVE's value, which has no constant before API 33.
    private static final String SENSITIVE = "android.content.extra.IS_SENSITIVE";
    private static final Handler sMain = new Handler(Looper.getMainLooper());

    // When this app last copied something, as Android stamps the clip: a listener hears of a copy
    // only while its app is in front, so what comes to it is this app's own.
    private static long sOurs;
    private static ClipboardManager sWatched;

    private Clip() {}

    static void watch(Context context) {
        if (sWatched != null) return;
        sWatched = context.getApplicationContext().getSystemService(ClipboardManager.class);
        sWatched.addPrimaryClipChangedListener(
                () -> {
                    ClipDescription about = sWatched.getPrimaryClipDescription();
                    if (about != null) sOurs = about.getTimestamp();
                });
    }

    /** What the clipboard says it holds, which tells no one; null unless it is text to read. */
    private static ClipDescription aboutText() {
        ClipDescription about =
                OsKit.activity().getSystemService(ClipboardManager.class).getPrimaryClipDescription();
        if (about == null || !about.hasMimeType("text/*")) return null;
        return about.getExtras() != null && about.getExtras().getBoolean(SENSITIVE) ? null : about;
    }

    /**
     * Whether it holds text this app can't say it copied itself: another app's, or its own from
     * before it last started. Nothing is read, so Android tells the person nothing.
     */
    static boolean theirs() {
        ClipDescription about = aboutText();
        return about != null && about.getTimestamp() != sOurs;
    }

    /**
     * Puts a secret a person copied, a password, on the clipboard as a clip marked sensitive:
     * Android 13 and later show no preview of it, and keyboards that keep a clipboard's history
     * leave it out.
     */
    static void copySecret(String text) {
        sMain.post(
                () -> {
                    ClipData clip = ClipData.newPlainText("", text);
                    PersistableBundle extras = new PersistableBundle();
                    extras.putBoolean(SENSITIVE, true);
                    clip.getDescription().setExtras(extras);
                    OsKit.activity().getSystemService(ClipboardManager.class).setPrimaryClip(clip);
                });
    }

    /**
     * The text copied, or a web address copied as one, in UTF-8; null for nothing, for anything
     * else, and for a clip marked sensitive, which is never read. Android 12 and later tell the
     * person when an app reads what another copied, so it is read only as they ask to paste.
     */
    static byte[] text() {
        if (aboutText() == null) return null;
        ClipData clip = OsKit.activity().getSystemService(ClipboardManager.class).getPrimaryClip();
        if (clip == null || clip.getItemCount() == 0) return null;
        ClipData.Item item = clip.getItemAt(0);
        CharSequence text = item.getText();
        Uri uri = item.getUri();
        if (text == null && uri != null && ("https".equals(uri.getScheme()) || "http".equals(uri.getScheme()))) {
            text = uri.toString();
        }
        return text == null ? null : text.toString().getBytes(StandardCharsets.UTF_8);
    }
}
