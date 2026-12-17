package clip

import "sync"

// Fake is a Clipboard for tests: it keeps the secrets copied, in order.
type Fake struct {
	mu     sync.Mutex
	copied []string
	text   string
	theirs bool
}

var _ Clipboard = (*Fake)(nil)

func (f *Fake) CopySecret(text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copied = append(f.copied, text)
}

// Copied is every secret copied, in order.
func (f *Fake) Copied() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.copied...)
}

func (f *Fake) Text() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.text
}

func (f *Fake) Theirs() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.theirs && f.text != ""
}

// SetText has the clipboard hold text, as a Copy does: this app's, or with theirs another's.
func (f *Fake) SetText(text string, theirs bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.text, f.theirs = text, theirs
}
