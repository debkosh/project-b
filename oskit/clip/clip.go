// Package clip is the clipboard: the secret copy, a password a person copied, marked so that what
// keeps or shows the clipboard's history leaves it out, and the text copied last. The Mac and
// Android have halves; on Linux no portal marks a secret, and the app writes the clipboard itself.
package clip

// Clipboard is the OS's clipboard.
type Clipboard interface {
	// CopySecret puts text on the clipboard, marked a secret: on the Mac the pasteboard's
	// concealed and transient types beside it, which clipboard managers and Universal
	// Clipboard's history honour; on Android the clip's sensitive flag, which also hides the
	// system's preview of it from Android 13.
	CopySecret(text string)
	// Text is the text on the clipboard, "" when it holds none or what it holds is marked a
	// secret. Android 12 and later tell the person when it was another app's, so call it only
	// as they ask to paste.
	Text() string
	// Theirs is whether it holds text that Text would tell the person it read: on Android, what
	// this app didn't copy since it started. It reads nothing itself. Never on the Mac.
	Theirs() bool
}
