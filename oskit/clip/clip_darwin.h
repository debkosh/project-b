// The Mac's clipboard, in clip_darwin.m. Any thread may copy: it hops to the main thread.

#ifndef OSKIT_CLIP_CLIP_DARWIN_H_
#define OSKIT_CLIP_CLIP_DARWIN_H_

// Puts text on the general pasteboard with the concealed and transient types beside it
// (nspasteboard.org), so clipboard managers and history skip it.
void oskit_clip_copy_secret(const char* text);

// The general pasteboard's text, which the caller frees, or NULL when it has none or what it
// has is concealed. Main thread.
char* oskit_clip_text(void);

#endif  // OSKIT_CLIP_CLIP_DARWIN_H_
