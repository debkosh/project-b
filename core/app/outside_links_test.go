package app_test

import (
	"slices"
	"testing"
	"time"
)

// handedAfter waits for the OS to have been handed n links, and returns them.
func (r *rig) handedAfter(n int) []string {
	r.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		r.e.Settle()
		if h := r.sys.Handed(); len(h) >= n || time.Now().After(deadline) {
			return h
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A page's pressed tel: link goes to the OS's app for it and the tab stays where it was; the
// page's own script going there hands nothing over, as a frame's or a redirect's doesn't in
// the engine.
func TestAPressedPhoneLinkGoesToTheOS(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://shop.example/")
	tab := r.activeID()
	r.e.Fire(1, tab, "navigate", "tel:+911234567890")
	r.e.Settle()
	if h := r.sys.Handed(); len(h) != 0 {
		t.Fatalf("a script's navigation was handed over: %v", h)
	}
	r.e.Fire(1, tab, "link", "tel:+911234567890")
	if h := r.handedAfter(1); !slices.Equal(h, []string{"tel:+911234567890"}) {
		t.Fatalf("handed %v", h)
	}
	if u := r.urls(); !slices.Equal(u, []string{"https://shop.example/"}) {
		t.Fatalf("the tabs went to %v", u)
	}
	if r.settingsIn(1) != 0 {
		t.Fatal("another app's link opened settings")
	}
}

// With no app for it, an intent: link loads its browser fallback in the tab; one naming an
// app with no fallback tries the store's app, then loads the store's page; a tel: no app
// takes loads nothing.
func TestAnIntentLinkWithNoAppFallsBack(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.sys.NoApps(true)
	r.visit("https://maps.example/")
	tab := r.activeID()
	r.e.Fire(1, tab, "link", "tel:+911234567890")
	r.handedAfter(1)
	r.e.Settle()
	if u := r.urls(); !slices.Equal(u, []string{"https://maps.example/"}) {
		t.Fatalf("a tel: with no app went to %v", u)
	}
	r.e.Fire(1, tab, "link", "intent://maps.example/dir?to=Pune#Intent;scheme=https;package=com.example.maps;S.browser_fallback_url=https%3A%2F%2Fmaps.example%2Fdir%3Fto%3DPune;end")
	r.waitForTab(func(t map[string]any) bool {
		return t["url"] == "https://maps.example/dir?to=Pune" && t["loading"] == false
	})
	r.e.Fire(1, tab, "link", "intent://scan/#Intent;scheme=zxing;package=com.example.scanner;end")
	r.waitForTab(func(t map[string]any) bool {
		return t["url"] == "https://play.google.com/store/apps/details?id=com.example.scanner" && t["loading"] == false
	})
	if h := r.sys.Handed(); !slices.Contains(h, "market://details?id=com.example.scanner") {
		t.Fatalf("the store's app was not tried: %v", h)
	}
}
