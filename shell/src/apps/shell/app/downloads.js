import { reactive } from 'vue';

// begun says a download has begun in this window, which shows the Downloads button until the
// window closes.
export const downloads = reactive({ begun: false });
