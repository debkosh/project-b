package httpsfirst

import (
	"testing"
	"time"
)

// Only an address on the public internet, on the default port, is tried over https: the
// machine itself, the local network and a port of its own load as asked.
func TestOnlyPublicAddressesAreTried(t *testing.T) {
	for u, want := range map[string]bool{
		"http://example.com/menu":     true,
		"http://www.example.co.uk/":   true,
		"http://example.com:80/":      true,
		"http://blog.example.dev/a?b": true,
		"https://example.com/":        false,
		"http://example.com:8080/":    false,
		"http://localhost/":           false,
		"http://app.localhost/":       false,
		"http://127.0.0.1/":           false,
		"http://192.168.1.1/":         false,
		"http://[::1]/":               false,
		"http://router/":              false,
		"http://printer.local/":       false,
		"http://wiki.internal/":       false,
		"http://shop.test/":           false,
		"ftp://example.com/":          false,
		"about:blank":                 false,
	} {
		if got := Tried(u); got != want {
			t.Errorf("Tried(%q) = %v", u, got)
		}
	}
}

// A host allowed stays so in its workspace alone, for 15 days from its last visit; Remove,
// Clear and Forget take it off, and the list is kept across a start.
func TestAHostIsAllowedForFifteenDaysByWorkspace(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	a := New(dir)
	a.SetClock(clock)
	changed := 0
	a.OnChanged(func() { changed++ })

	a.Allow("", "Example.com")
	a.Allow("", "router")
	if !a.Visit("", "example.com") || a.Visit("work", "example.com") || a.Visit("", "router") {
		t.Fatal("allowed in its workspace alone, and a local name is never kept")
	}
	if until, ok := a.Until("", "example.com"); !ok || !until.Equal(now.Add(15*24*time.Hour)) {
		t.Fatalf("until %v %v", until, ok)
	}

	// A visit on day 10 keeps it to day 25; the list is read back as a start reads it.
	now = now.Add(10 * 24 * time.Hour)
	a.Visit("", "example.com")
	b := New(dir)
	b.SetClock(clock)
	if until, ok := b.Until("", "example.com"); !ok || !until.Equal(now.Add(Keep)) {
		t.Fatalf("after a visit and a start: %v %v", until, ok)
	}
	now = now.Add(Keep + time.Minute)
	if b.Visit("", "example.com") {
		t.Fatal("still allowed after 15 days with no visit")
	}
	if _, ok := b.hosts[""]; ok {
		t.Fatalf("a lapsed host stays in the file: %v", b.hosts)
	}

	a = New(dir)
	a.SetClock(clock)
	a.Allow("", "old.example.com")
	a.Allow("work", "old.example.com")
	a.Remove("work", "old.example.com")
	if !a.Visit("", "old.example.com") || a.Visit("work", "old.example.com") {
		t.Fatal("Remove takes one workspace's")
	}
	a.Allow("work", "new.example.com")
	a.Forget("work")
	if a.Visit("work", "new.example.com") {
		t.Fatal("a deleted workspace's hosts stay")
	}
	since := now.Unix()
	now = now.Add(time.Hour)
	a.Allow("", "later.example.com")
	a.Clear(since + 1)
	if !a.Visit("", "old.example.com") || a.Visit("", "later.example.com") {
		t.Fatal("Clear from a time takes those allowed since")
	}
	a.Clear(0)
	if a.Visit("", "old.example.com") || len(a.hosts) != 0 {
		t.Fatalf("Clear from the start leaves %v", a.hosts)
	}
	if changed == 0 {
		t.Fatal("no change told")
	}
}
