package dev.projectb.browser;

/**
 * The Go core. Loading this library is what starts Go's runtime, and that has to happen in the main
 * process only, so only BrowserActivity touches this class. An activity with no android:process
 * never runs in a renderer or a GPU process. Content's own loader doesn't know about this library,
 * so nothing loads it on a child's way up. The blocker's and translation's libraries, which the
 * core links (docs/blocking.md, docs/translate.md), load first, so the core finds them.
 */
final class GoCore {
    static {
        System.loadLibrary("pbblock");
        System.loadLibrary("pbtranslate");
        System.loadLibrary("project_b_go");
    }

    private GoCore() {}

    /**
     * The Go core's start, before content's: it reads the command line, the program first, and
     * claims the profile it names. Null when this copy quits; else the switches Go added, for
     * content's command line.
     */
    static native String[] init(String[] commandLine);

    /** The address of the table of Go's functions, for the content library. */
    static native long table();

    /** How check id of the person ended: 0 verified, 1 not, 2 no screen lock. */
    static native void personVerified(int id, int verdict);

    /** How scan id of a code ended: its text, or ok false when nothing was read. */
    static native void codeScanned(int id, String text, boolean ok);

    /** What to say of a code the open scanner read, UTF-8: system.ScanPanel as JSON. */
    static native byte[] codeRead(byte[] text);

    /** A press on what the scanner said of a code, once it has closed: what the button does. */
    static native void codePressed(byte[] text, String action);

    /** How question id about Bluetooth ended: 0 on, 1 not allowed, 2 left off. */
    static native void bluetoothAnswered(int id, int answer);
}
