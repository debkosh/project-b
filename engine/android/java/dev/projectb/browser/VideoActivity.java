package dev.projectb.browser;

import android.app.Activity;
import android.content.Intent;
import android.content.res.Configuration;
import android.graphics.Color;
import android.os.Bundle;
import android.util.Log;

/** The small window of a video whose tab was left (docs/popout-video.md, FloatingVideo). */
public final class VideoActivity extends Activity {
    private FloatingVideo video;
    private boolean stopped;

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        // Android may bring the window back in a process with no engine, or no video.
        if (!BrowserWindow.running()) {
            finish();
            return;
        }
        getWindow().getDecorView().setBackgroundColor(Color.BLACK);
        video = new FloatingVideo(this, this::finish);
        if (video.view() == null) {
            finish();
            return;
        }
        setContentView(video.view());
        if (getIntent().hasExtra(FloatingVideo.LAUNCHED)) {
            setPictureInPictureParams(video.params());
        } else {
            enterPictureInPictureMode(video.params());
        }
    }

    @Override
    protected void onStart() {
        super.onStart();
        stopped = false;
    }

    // Closed, or the phone locked: the window goes and the video waits.
    @Override
    protected void onStop() {
        super.onStop();
        stopped = true;
        if (video != null) video.press(FloatingVideo.CLOSED);
    }

    // Expanded, when it isn't stopped: the video's tab comes back.
    @Override
    public void onPictureInPictureModeChanged(boolean in, Configuration config) {
        super.onPictureInPictureModeChanged(in, config);
        Log.i(FloatingVideo.TAG, "in picture in picture " + in + ", stopped " + stopped);
        if (in || stopped || video == null) return;
        startActivity(
                new Intent(this, BrowserActivity.class)
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_NO_USER_ACTION));
        video.press(FloatingVideo.BACK_TO_TAB);
    }

    @Override
    protected void onDestroy() {
        if (video != null) video.destroy();
        super.onDestroy();
    }
}
