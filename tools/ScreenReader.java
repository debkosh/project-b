import android.app.UiAutomation;
import android.graphics.Point;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.*;
import java.lang.reflect.Method;
import java.nio.file.Files;

/**
 * Android's own "uiautomator dump", kept running for drive_android.py: each dump starts a new
 * process and waits for a second in which nothing on screen changes, 1.2 to 2.3 seconds a look.
 * A line in asks for a look, and says how many milliseconds of stillness to wait for; the
 * same XML comes back, then a line with a full stop.
 */
public class ScreenReader {
    public static void main(String[] args) throws Exception {
        Class<?> wrapper = Class.forName("com.android.uiautomator.core.UiAutomationShellWrapper");
        Class<?> dumper = Class.forName("com.android.uiautomator.core.AccessibilityNodeInfoDumper");
        Object shell = wrapper.getConstructor().newInstance();
        wrapper.getMethod("connect").invoke(shell);
        wrapper.getMethod("setCompressedLayoutHierarchy", boolean.class).invoke(shell, false);
        UiAutomation automation = (UiAutomation) wrapper.getMethod("getUiAutomation").invoke(shell);
        Object global = Class.forName("android.hardware.display.DisplayManagerGlobal").getMethod("getInstance").invoke(null);
        Method real = global.getClass().getMethod("getRealDisplay", int.class);
        Method dump = null;
        for (Method m : dumper.getMethods()) if (m.getName().equals("dumpWindowToFile") && m.getParameterCount() == 5) dump = m;
        File file = new File("/data/local/tmp/screenreader.xml");
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in));
        PrintStream out = new PrintStream(new FileOutputStream(FileDescriptor.out), false, "UTF-8");
        out.println("ready"); out.flush();
        for (String line; (line = in.readLine()) != null; ) {
            try {
                int quiet = Integer.parseInt(line.trim());
                if (quiet > 0) automation.waitForIdle(quiet, 10000);
                // Android keeps what it has read, and isn't always told that some of it has gone:
                // a question sent away was still there three seconds on. This empties it.
                automation.setServiceInfo(automation.getServiceInfo());
                AccessibilityNodeInfo root = automation.getRootInActiveWindow();
                if (root != null) {
                    android.view.Display display = (android.view.Display) real.invoke(global, 0);
                    Point size = new Point();
                    display.getRealSize(size);
                    file.delete();
                    dump.invoke(null, root, file, display.getRotation(), size.x, size.y);
                    out.write(Files.readAllBytes(file.toPath()));
                } else out.print("ERROR: no root");
            } catch (Throwable e) {
                out.print("ERROR: " + (e.getCause() != null ? e.getCause() : e));
            }
            out.print("\n.\n"); out.flush();
        }
        wrapper.getMethod("disconnect").invoke(shell);
        System.exit(0);
    }
}
