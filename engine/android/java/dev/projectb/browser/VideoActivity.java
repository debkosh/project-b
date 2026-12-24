package dev.projectb.browser;

import android.app.Activity;
import android.content.res.Configuration;
import android.graphics.Color;
import android.graphics.Rect;
import android.os.Bundle;
import android.util.Log;
import android.view.View;
import android.widget.FrameLayout;

/** The small window of a video whose tab was left (docs/popout-video.md, FloatingVideo). */
public final class VideoActivity extends Activity {
    private FloatingVideo video;
    private boolean stopped;
    private boolean expanded;

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        // Android may bring the window back in a process with no engine, or no video.
        if (!BrowserWindow.running()) {
            finish();
            return;
        }
        video = new FloatingVideo(this, this::finish);
        if (video.view() == null) {
            finish();
            return;
        }
        // It opens over the whole app, see-through (Window.Video), with the video where it was in
        // its page: Android shrinks that place alone, so nothing else shows on the way.
        Rect at = getIntent().getSourceBounds();
        FrameLayout.LayoutParams place = all();
        if (at != null) {
            place = new FrameLayout.LayoutParams(at.width(), at.height());
            place.leftMargin = at.left;
            place.topMargin = at.top;
            video.from(at);
        }
        FrameLayout frame = new FrameLayout(this);
        // The place is the screen's, so under the status bar too.
        frame.setSystemUiVisibility(
                View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                        | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                        | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
        frame.addView(video.view(), place);
        setContentView(frame);
        enterPictureInPictureMode(video.params());
    }

    private static FrameLayout.LayoutParams all() {
        return new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT);
    }

    @Override
    protected void onStart() {
        super.onStart();
        stopped = false;
    }

    // Expanded: the video's tab comes back, and this goes from over the app. Not before Android has
    // this window in front: gone sooner, with another app or the home screen in front, the app
    // stayed behind them.
    @Override
    protected void onResume() {
        super.onResume();
        Log.i(FloatingVideo.TAG, "resumed, expanded " + expanded);
        if (expanded && video != null) {
            video.press(FloatingVideo.BACK_TO_TAB);
            overridePendingTransition(0, 0);
        }
    }

    // Closed, or the phone locked: the window goes and the video waits.
    @Override
    protected void onStop() {
        super.onStop();
        stopped = true;
        if (video != null) video.press(FloatingVideo.CLOSED);
    }

    @Override
    public void onPictureInPictureModeChanged(boolean in, Configuration config) {
        super.onPictureInPictureModeChanged(in, config);
        Log.i(FloatingVideo.TAG, "in picture in picture " + in + ", stopped " + stopped);
        if (video == null || video.view() == null) return;
        if (in) {
            getWindow().getDecorView().setBackgroundColor(Color.BLACK);
            video.view().setLayoutParams(all());
        } else if (!stopped) {
            expanded = true;
        }
    }

    @Override
    protected void onDestroy() {
        if (video != null) video.destroy();
        super.onDestroy();
    }
}
