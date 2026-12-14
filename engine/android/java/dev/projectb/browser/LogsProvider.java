package dev.projectb.browser;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.content.Context;
import android.database.Cursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;

import java.io.File;
import java.io.FileNotFoundException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;

/**
 * The app's logs for termulaa alone, at content://dev.projectb.browser.logs/<name>
 * (docs/logging.md, "Read by termulaa"; termulaa's docs/phone-agent.md, "Other apps' logs"):
 * {@code list} names the rest, one per line; the profile's timelines and crash logs, and the
 * newest report, each as it is, read only; {@code logcat} is the app's own lines of Android's
 * log. Only an app signed with termulaa's key holds the permission that reads it (the
 * manifest's SHARE_LOGS). No Go: it answers before the app has started, and while it is gone.
 */
public class LogsProvider extends ContentProvider {
    private static final String[] FILES = {
        "timeline.log", "timeline.previous.log", "crash.log", "crashes.log", "report"
    };

    @Override
    public boolean onCreate() {
        return true;
    }

    @Override
    public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        Context context = getContext();
        String name = uri.getLastPathSegment();
        if (context == null || name == null) throw new FileNotFoundException(String.valueOf(uri));
        // The profile, as BrowserActivity gives Go its --user-data-dir: PathUtils's data folder.
        File profile = new File(context.getDir("project_b", Context.MODE_PRIVATE), "profile");
        switch (name) {
            case "list":
                return text(String.join("\n", FILES) + "\nlogcat\n");
            case "timeline.log":
            case "timeline.previous.log":
            case "crash.log":
            case "crashes.log":
                return open(new File(profile, name));
            case "report":
                return open(newest(new File(profile, "reports")));
            case "logcat":
                return logcat();
            default:
                throw new FileNotFoundException("no log named " + name + "; read list");
        }
    }

    private static ParcelFileDescriptor open(File file) throws FileNotFoundException {
        if (file == null || !file.isFile()) throw new FileNotFoundException("none yet");
        return ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY);
    }

    // The newest report the Report page wrote, by its name: each is named for its time in UTC.
    private static File newest(File reports) {
        File[] all = reports.listFiles((dir, n) -> n.startsWith("project-b-report-"));
        File best = null;
        if (all != null) {
            for (File f : all) {
                if (best == null || f.getName().compareTo(best.getName()) > 0) best = f;
            }
        }
        return best;
    }

    private interface Writer {
        void write(OutputStream out) throws IOException;
    }

    private static ParcelFileDescriptor text(String s) throws FileNotFoundException {
        return pipe(out -> out.write(s.getBytes(StandardCharsets.UTF_8)));
    }

    // An app may read its own lines of Android's log with no permission.
    private static ParcelFileDescriptor logcat() throws FileNotFoundException {
        return pipe(out -> {
            Process p = new ProcessBuilder("/system/bin/logcat", "-d", "-v", "time")
                    .redirectErrorStream(true).start();
            try (InputStream in = p.getInputStream()) {
                byte[] buf = new byte[64 * 1024];
                for (int n; (n = in.read(buf)) > 0; ) out.write(buf, 0, n);
            }
            try {
                p.waitFor();
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
        });
    }

    // What is made on the spot goes through a pipe, written from a thread of its own.
    private static ParcelFileDescriptor pipe(Writer writer) throws FileNotFoundException {
        ParcelFileDescriptor[] ends;
        try {
            ends = ParcelFileDescriptor.createPipe();
        } catch (IOException e) {
            throw new FileNotFoundException(e.getMessage());
        }
        ParcelFileDescriptor writeEnd = ends[1];
        new Thread(() -> {
            try (OutputStream out = new ParcelFileDescriptor.AutoCloseOutputStream(writeEnd)) {
                writer.write(out);
            } catch (IOException e) {
                // The reader went: nothing to tell.
            }
        }, "LogsProvider").start();
        return ends[0];
    }

    @Override
    public String getType(Uri uri) {
        return "text/plain";
    }

    @Override
    public Cursor query(Uri uri, String[] projection, String selection, String[] args, String order) {
        return null;
    }

    @Override
    public Uri insert(Uri uri, ContentValues values) {
        return null;
    }

    @Override
    public int delete(Uri uri, String selection, String[] args) {
        return 0;
    }

    @Override
    public int update(Uri uri, ContentValues values, String selection, String[] args) {
        return 0;
    }
}
