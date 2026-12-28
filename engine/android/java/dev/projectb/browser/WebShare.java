package dev.projectb.browser;

import android.content.Context;

import org.chromium.base.FileProviderUtils;
import org.chromium.base.FileUtils;
import org.chromium.base.Log;
import org.chromium.base.task.PostTask;
import org.chromium.base.task.TaskTraits;
import org.chromium.components.browser_ui.share.ShareHelper;
import org.chromium.components.browser_ui.share.ShareImageFileUtils;
import org.chromium.components.browser_ui.share.ShareParams;
import org.chromium.components.browser_ui.webshare.ShareServiceImpl;
import org.chromium.content_public.browser.InterfaceRegistrar;
import org.chromium.content_public.browser.PermissionsPolicyFeature;
import org.chromium.content_public.browser.RenderFrameHost;
import org.chromium.content_public.browser.WebContents;
import org.chromium.content_public.browser.WebContentsStatics;
import org.chromium.services.service_manager.InterfaceFactory;
import org.chromium.ui.base.WindowAndroid;
import org.chromium.webshare.mojom.ShareService;

import java.io.File;
import java.io.IOException;

/**
 * A page's navigator.share: Chromium's own service, which holds it to a press and to the files
 * a page may share, over Android's share sheet. This says which window it opens in.
 */
final class WebShare implements ShareServiceImpl.WebShareDelegate {
    private final RenderFrameHost frame;

    private WebShare(RenderFrameHost frame) {
        this.frame = frame;
    }

    /** Gives every frame the service. Once, before a page loads. */
    static void register(Context context) {
        // Where it keeps a shared file is in res/xml/updates.xml.
        FileProviderUtils.setFileProviderUtil(new ClipboardImages(context)::uriOf);
        InterfaceRegistrar.Registry.addRenderFrameHostRegistrar(
                (registry, frame) ->
                        registry.addInterface(
                                ShareService.MANAGER,
                                (InterfaceFactory<ShareService>)
                                        () -> new ShareServiceImpl(new WebShare(frame))));
    }

    @Override
    public boolean canShare() {
        return getWindowAndroid() != null
                && frame.isFeatureEnabled(PermissionsPolicyFeature.WEB_SHARE);
    }

    @Override
    public boolean consumeTransientUserActivation() {
        return frame.consumeTransientUserActivation();
    }

    @Override
    public void share(ShareParams params) {
        ShareHelper.shareWithSystemShareSheetUi(params);
        PostTask.postTask(TaskTraits.BEST_EFFORT_MAY_BLOCK, WebShare::removeOldFiles);
    }

    /** Files shared a day ago or more go: the app that got one has read it by then. */
    private static void removeOldFiles() {
        try {
            File[] shared = ShareImageFileUtils.getSharedFilesDirectory().listFiles();
            if (shared == null) return;
            long old = System.currentTimeMillis() - 24 * 60 * 60 * 1000L;
            for (File one : shared) {
                if (one.lastModified() < old) FileUtils.recursivelyDeleteFile(one, null);
            }
        } catch (IOException e) {
            Log.w("pb.share", "old shared files stay", e);
        }
    }

    @Override
    public WindowAndroid getWindowAndroid() {
        WebContents page = WebContentsStatics.fromRenderFrameHost(frame);
        return page == null || page.isDestroyed() ? null : page.getTopLevelNativeWindow();
    }

    @Override
    public void terminateRendererDueToBadMessage(int reason) {
        frame.terminateRendererDueToBadMessage(reason);
    }
}
