import { focusPage, send } from '@/sdk/svelte.svelte.js';
import { over as make } from '@/ui/over.js';

// A sheet or a dialog marked use:over is all the keyboard and a screen reader can reach while
// it is up (ui/over.js). One for the shell, so that they know of each other.
export const over = make(() => send({ t: 'focusShell' }), focusPage);
