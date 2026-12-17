package dev.projectb.browser;

import android.Manifest;
import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Rect;
import android.graphics.RectF;
import android.net.Uri;
import android.net.wifi.WifiNetworkSuggestion;
import android.os.Build;
import android.os.Bundle;
import android.os.PersistableBundle;
import android.os.SystemClock;
import android.provider.Settings;
import android.util.Log;
import android.view.KeyEvent;
import android.widget.FrameLayout;
import android.widget.Toast;

import androidx.core.graphics.Insets;
import androidx.core.view.ViewCompat;
import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsCompat;

import com.google.zxing.BarcodeFormat;
import com.journeyapps.barcodescanner.BarcodeView;
import com.journeyapps.barcodescanner.DefaultDecoderFactory;

import org.json.JSONException;
import org.json.JSONObject;

import io.github.sudiptadeb.oskit.Open;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

/**
 * The QR scanner for a code of any kind (docs/passkeys.md, The scanner): ZXing's camera view,
 * which reads on, under our own drawing (ScanView). Go says what each code holds, and nothing
 * happens before a press. The panel stays on its code: another takes its place only once the
 * first has been out of view for a second, or the panel was swiped down.
 */
public final class ScanActivity extends Activity implements ScanView.Actions {
    static final String LOOK = "look";

    private static final String TAG = "scan";
    private static final int CAMERA_REQUEST = 1;
    private static final long GONE_MS = 1000;

    private BarcodeView mCamera;
    private ScanView mView;

    // The code the panel is about, or was until it was swiped down, with what Go said of it,
    // and when the camera last saw it.
    private String mCode;
    private JSONObject mPanel;
    private boolean mSwiped;
    private long mSeen;

    // Whether the question about the camera was asked, so a no to it isn't asked again at once.
    private boolean mAsked;

    // A code typed by a keyboard, until its Enter: what a hand-held scanner is.
    private final StringBuilder mTyped = new StringBuilder();

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        // Android may bring this screen back alone, after the app's process went: the Go core
        // that words the codes starts with the app's own screen.
        if (!GoSystem.attached()) {
            finish();
            return;
        }
        mAsked = saved != null;
        mView = new ScanView(this, getIntent().getStringExtra(LOOK), this);
        // Reads the whole width around the frame, so a code needn't be lined up with it.
        mCamera =
                new BarcodeView(this) {
                    @Override
                    protected Rect calculateFramingRect(Rect container, Rect surface) {
                        RectF frame = mView.frame(container.width(), container.height());
                        int half = Math.min(container.width(), container.height()) / 2;
                        Rect read = new Rect((int) frame.centerX() - half, (int) frame.centerY() - half,
                                (int) frame.centerX() + half, (int) frame.centerY() + half);
                        return read.intersect(container) && read.intersect(surface) ? read : surface;
                    }
                };
        mCamera.setDecoderFactory(new DefaultDecoderFactory(Collections.singletonList(BarcodeFormat.QR_CODE)));
        mCamera.decodeContinuous(result -> read(result.getText()));

        WindowCompat.setDecorFitsSystemWindows(getWindow(), false);
        getWindow().setStatusBarColor(0);
        getWindow().setNavigationBarColor(0);
        // The panel reaches under the system's buttons, with no strip of Android's behind them.
        getWindow().setNavigationBarContrastEnforced(false);
        WindowCompat.getInsetsController(getWindow(), mView).setAppearanceLightStatusBars(false);
        // The panel, with a code's words or its hint, is always what is behind them.
        WindowCompat.getInsetsController(getWindow(), mView).setAppearanceLightNavigationBars(!mView.getDark());
        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(0xff000000);
        root.addView(mCamera);
        root.addView(mView);
        setContentView(root);
        ViewCompat.setOnApplyWindowInsetsListener(
                mView,
                (v, insets) -> {
                    Insets bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() | WindowInsetsCompat.Type.displayCutout());
                    mView.inset(bars.left, bars.top, bars.right, bars.bottom);
                    return insets;
                });
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (mCamera == null) {
            return;
        }
        if (checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            if (mPanel != null && mPanel.optString("action").equals("cameraSettings")) {
                mPanel = null;
                mView.clear();
            }
            mCamera.resume();
        } else if (!mAsked) {
            mAsked = true;
            requestPermissions(new String[] {Manifest.permission.CAMERA}, CAMERA_REQUEST);
        } else {
            noCamera();
        }
    }

    @Override
    protected void onPause() {
        if (mCamera != null) {
            mCamera.pause();
        }
        super.onPause();
    }

    private void noCamera() {
        try {
            show(new JSONObject()
                    .put("icon", "camera")
                    .put("title", "Project B can't use the camera")
                    .put("detail", "Allow Camera for Project B in Android's settings.")
                    .put("button", "Open settings")
                    .put("action", "cameraSettings"));
        } catch (JSONException e) {
            throw new IllegalStateException(e);
        }
    }

    private void show(JSONObject panel) {
        mPanel = panel;
        mSwiped = false;
        mView.show(panel);
    }

    /** The camera sees a code. */
    private void read(String code) {
        if (code == null || code.isEmpty()) {
            return;
        }
        long now = SystemClock.uptimeMillis();
        boolean gone = now - mSeen > GONE_MS;
        if (code.equals(mCode)) {
            mSeen = now;
            if (!mSwiped || !gone) {
                return;
            }
        } else if (mCode != null && !gone && !mSwiped) {
            return;
        }
        mCode = code;
        mSeen = now;
        try {
            String said = new String(GoCore.codeRead(code.getBytes(StandardCharsets.UTF_8)), StandardCharsets.UTF_8);
            show(onThisPhone(new JSONObject(said)));
            getWindow().getDecorView().performHapticFeedback(android.view.HapticFeedbackConstants.VIRTUAL_KEY);
        } catch (JSONException e) {
            Log.e(TAG, "what Go says of a code", e);
        }
    }

    /** Go's panel with what only Android knows: the app a link opens in, or that none does. */
    private JSONObject onThisPhone(JSONObject panel) throws JSONException {
        String link = panel.optString("link");
        if (!link.isEmpty()) {
            String app = Open.appName(link);
            if (app == null) {
                panel.put("title", "No app here opens this").put("button", "Copy").put("action", "copy");
                panel.remove("other");
            } else if (!app.isEmpty() && panel.optString("icon").equals("app")) {
                panel.put("title", "Opens in " + app);
            }
        }
        // Android 10 has no question of its own to join a network: its Wi-Fi settings, with the
        // password copied on the way.
        if (panel.optString("action").equals("wifi") && Build.VERSION.SDK_INT < Build.VERSION_CODES.R) {
            panel.put("button", panel.optBoolean("secret") ? "Copy password and open Wi-Fi" : "Open Wi-Fi settings");
            panel.remove("other");
        }
        return panel;
    }

    // MARK: What the person presses

    @Override
    public void close() {
        finish();
    }

    @Override
    public void torch(boolean on) {
        mCamera.setTorch(on);
    }

    @Override
    public void dismissed() {
        mSwiped = true;
        mPanel = null;
    }

    @Override
    public void act(String action) {
        switch (action) {
            case "copy":
                copy(mPanel.optString("copy"), mPanel.optBoolean("secret"), "Copied");
                return;
            case "wifi":
                join(mPanel.optJSONObject("wifi"));
                return;
            case "cameraSettings":
                start(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", getPackageName(), null)));
                return;
            default:
                byte[] code = mCode.getBytes(StandardCharsets.UTF_8);
                finish();
                GoSystem.codePressed(code, action);
        }
    }

    private void copy(String text, boolean secret, String said) {
        ClipData clip = ClipData.newPlainText("", text);
        if (secret) {
            PersistableBundle extras = new PersistableBundle();
            // ClipDescription.EXTRA_IS_SENSITIVE, which has no name before Android 13.
            extras.putBoolean("android.content.extra.IS_SENSITIVE", true);
            clip.getDescription().setExtras(extras);
        }
        getSystemService(ClipboardManager.class).setPrimaryClip(clip);
        // From Android 13 the system says so itself.
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) {
            Toast.makeText(this, said, Toast.LENGTH_LONG).show();
        }
    }

    /** Android's own question whether to save and join the network. */
    private void join(JSONObject wifi) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            try {
                WifiNetworkSuggestion.Builder network =
                        new WifiNetworkSuggestion.Builder()
                                .setSsid(wifi.optString("name"))
                                .setIsHiddenSsid(wifi.optBoolean("hidden"));
                String password = wifi.optString("password");
                if (wifi.optString("security").equals("sae")) {
                    network.setWpa3Passphrase(password);
                } else if (wifi.optString("security").equals("wpa")) {
                    network.setWpa2Passphrase(password);
                }
                ArrayList<WifiNetworkSuggestion> networks = new ArrayList<>(List.of(network.build()));
                Intent add = new Intent(Settings.ACTION_WIFI_ADD_NETWORKS);
                add.putParcelableArrayListExtra(Settings.EXTRA_WIFI_NETWORK_LIST, networks);
                if (start(add)) {
                    return;
                }
            } catch (IllegalArgumentException e) {
                // A password of a kind Android takes by hand alone.
                Log.w(TAG, "a network Android can't be given");
            }
        }
        if (!wifi.optString("password").isEmpty()) {
            copy(wifi.optString("password"), true, "Password copied. Paste it when Android asks.");
        }
        start(new Intent(Settings.ACTION_WIFI_SETTINGS));
    }

    private boolean start(Intent intent) {
        try {
            startActivity(intent);
            return true;
        } catch (ActivityNotFoundException e) {
            Log.w(TAG, "no screen for " + intent.getAction());
            return false;
        }
    }

    /**
     * A hand-held scanner is a keyboard that types the code and then Enter. An Enter with
     * nothing typed before it is the person's, on the button that has the keyboard.
     */
    @Override
    public boolean dispatchKeyEvent(KeyEvent e) {
        if (e.getAction() == KeyEvent.ACTION_DOWN && mView != null) {
            if (e.getKeyCode() == KeyEvent.KEYCODE_ENTER && mTyped.length() > 0) {
                String code = mTyped.toString();
                mTyped.setLength(0);
                read(code);
                return true;
            }
            int c = e.getUnicodeChar();
            if (c > ' ' || (c == ' ' && mTyped.length() > 0)) {
                mTyped.appendCodePoint(c);
                return true;
            }
        }
        return super.dispatchKeyEvent(e);
    }
}
