package app_test

import (
	"fmt"
	"strings"
	"testing"

	"projectb/engine"
)

// lay reports window 1's layout with these tabs on screen, side by side.
func (r *rig) lay(ids ...engine.TabID) {
	var l []string
	for i, id := range ids {
		l = append(l, fmt.Sprintf(`{"tab":%d,"rect":{"x":%d,"y":48,"w":200,"h":552}}`, id, i*200))
	}
	r.shell(`{"t":"layout","tabs":[` + strings.Join(l, ",") + `],"viewW":800,"viewH":600}`)
	r.e.Settle()
}

func (r *rig) sound(id engine.TabID) engine.Sound {
	var s engine.Sound
	r.e.Post(func() {
		t, _ := r.a.Tabs.Get(id)
		s = engine.Sound{Audible: t.Audible, Muted: t.Muted, Floating: t.Floating}
	})
	r.e.Settle()
	return s
}

// playing starts the app with tab 1 on screen, its page making sound, and tab 2 behind it.
func playing(t *testing.T) *rig {
	r := start(t, t.TempDir())
	t.Cleanup(r.stop)
	r.visit("https://a.test/")
	r.shell(`{"t":"newTab"}`)
	r.waitFor(isTabs(2))
	r.shell(`{"t":"activateTab","id":1}`)
	r.lay(1)
	r.e.Fire(1, 1, "sound", "on")
	r.e.Settle()
	return r
}

func (r *rig) floats(t *testing.T, when string, id engine.TabID, want bool) {
	t.Helper()
	if s := r.sound(id); s.Floating != want {
		t.Fatalf("%s: %+v, floating should be %v", when, s, want)
	}
}

func TestAVideoFloatsWhenItsTabIsLeft(t *testing.T) {
	r := playing(t)
	r.floats(t, "on screen", 1, false)
	r.shell(`{"t":"activateTab","id":2}`)
	r.lay(2)
	r.floats(t, "left", 1, true)
	r.shell(`{"t":"activateTab","id":1}`)
	r.lay(1)
	r.floats(t, "back", 1, false)
	if !r.sound(1).Audible {
		t.Fatal("back in its page, it stopped")
	}
}

func TestAVideoStaysWhileItsTabIsInASplit(t *testing.T) {
	r := playing(t)
	r.lay(1, 2)
	r.shell(`{"t":"activateTab","id":2}`)
	r.lay(1, 2)
	r.shell(`{"t":"activateTab","id":1}`)
	r.lay(2, 1)
	r.floats(t, "in a split", 1, false)
}

// A shell that draws over the active tab's page leaves it out of its layout: going on to
// another tab from there leaves it.
func TestAVideoStaysUnderWhatAShellDraws(t *testing.T) {
	r := playing(t)
	r.lay()
	r.floats(t, "drawn over", 1, false)
	r.shell(`{"t":"activateTab","id":2}`)
	r.lay(2)
	r.floats(t, "left from there", 1, true)
}

func TestAVideoStaysWhenItsTabMovesWindow(t *testing.T) {
	r := playing(t)
	r.e.Fire(1, 0, "menu", "tab.moveToNewWindow")
	r.e.Settle()
	r.lay(2)
	r.floats(t, "moved", 1, false)
}

func TestWhatDoesNotFloat(t *testing.T) {
	for name, set := range map[string]func(r *rig){
		"muted":  func(r *rig) { r.shell(`{"t":"muteTab","id":1,"on":true}`) },
		"silent": func(r *rig) { r.e.Fire(1, 1, "sound", "") },
		"off":    func(r *rig) { r.e.Post(func() { r.a.Prefs.SetFloatVideo(false) }) },
	} {
		r := playing(t)
		set(r)
		r.e.Settle()
		r.shell(`{"t":"activateTab","id":2}`)
		r.lay(2)
		r.floats(t, name, 1, false)
	}
}

func (r *rig) leaves(t *testing.T, when string, want engine.TabID) {
	t.Helper()
	var got engine.TabID
	r.e.Post(func() { got = r.e.LeaveVideo() })
	r.e.Settle()
	if got != want {
		t.Fatalf("%s: leaving the app floats tab %d, want %d", when, got, want)
	}
}

// Leaving the app floats the video on screen, and nothing from the tab switcher, which draws
// over the page, or from a tab left behind another.
func TestWhatFloatsAsTheAppIsLeft(t *testing.T) {
	r := playing(t)
	r.leaves(t, "on screen", 1)
	// A phone's shells keep the page in their layout under the switcher, and claim it all.
	r.shell(`{"t":"layout","tabs":[{"tab":1,"rect":{"x":0,"y":0,"w":400,"h":752}}],"shell":[{"x":0,"y":752,"w":400,"h":48}],"viewW":400,"viewH":800}`)
	r.e.Settle()
	r.leaves(t, "with the bar at its foot", 1)
	r.shell(`{"t":"layout","tabs":[{"tab":1,"rect":{"x":0,"y":0,"w":400,"h":752}}],"shell":[{"x":0,"y":0,"w":400,"h":752.4}],"viewW":400,"viewH":800}`)
	r.e.Settle()
	r.leaves(t, "in the switcher", 0)
	r.lay(1)
	r.leaves(t, "back from the switcher", 1)
	r.shell(`{"t":"activateTab","id":2}`)
	r.lay(2)
	r.leaves(t, "on another tab", 0)
	r.shell(`{"t":"activateTab","id":1}`)
	r.lay(1)
	r.shell(`{"t":"muteTab","id":1,"on":true}`)
	r.e.Settle()
	r.leaves(t, "muted", 0)
	r.shell(`{"t":"muteTab","id":1,"on":false}`)
	r.e.Settle()
	r.leaves(t, "unmuted", 1)
	r.e.Post(func() { r.a.Prefs.SetFloatVideo(false) })
	r.e.Settle()
	r.leaves(t, "switched off", 0)
	r.e.Post(func() { r.a.Prefs.SetFloatVideo(true) })
	r.e.Settle()
	r.leaves(t, "switched on", 1)
	r.e.Fire(1, 1, "sound", "")
	r.e.Settle()
	r.leaves(t, "paused", 0)
}

// The shell's mark mutes a tab, open or not, and Mute Tab the active one, reading Unmute Tab
// then. A tab that stops playing says so, with nothing else changed.
func TestMutingATab(t *testing.T) {
	r := playing(t)
	r.shell(`{"t":"activateTab","id":2}`)
	r.shell(`{"t":"muteTab","id":1,"on":true}`)
	r.waitForTab(func(t map[string]any) bool { return t["id"] == 1.0 && t["muted"] == true && t["audible"] == true })
	r.shell(`{"t":"activateTab","id":1}`)
	r.e.Fire(1, 0, "menu", "tab.mute")
	r.waitForTab(func(t map[string]any) bool { return t["id"] == 1.0 && t["muted"] == nil && t["audible"] == true })
	r.e.Fire(1, 0, "menu", "tab.mute")
	r.waitForTab(func(t map[string]any) bool { return t["id"] == 1.0 && t["muted"] == true })
	r.e.Fire(1, 1, "sound", "")
	r.waitForTab(func(t map[string]any) bool { return t["id"] == 1.0 && t["muted"] == true && t["audible"] == nil })
}

// Mute Tab is off on a silent tab, on once the page plays, and reads Unmute Tab while muted.
func TestMuteTabInTheMenuFollowsTheSound(t *testing.T) {
	r := playing(t)
	item := func() string {
		var found string
		var walk func([]engine.MenuItem)
		walk = func(items []engine.MenuItem) {
			for _, it := range items {
				if it.Action == "tab.mute" {
					found = fmt.Sprint(it.Title, " ", it.Enabled)
				}
				walk(it.Items)
			}
		}
		r.e.Post(func() { walk(r.e.Menu()) })
		r.e.Settle()
		return found
	}
	want := func(when, title string) {
		t.Helper()
		if got := item(); got != title {
			t.Fatalf("%s: %q, want %q", when, got, title)
		}
	}
	want("playing", "Mute Tab true")
	r.shell(`{"t":"muteTab","id":1,"on":true}`)
	want("muted", "Unmute Tab true")
	r.shell(`{"t":"muteTab","id":1,"on":false}`)
	r.e.Fire(1, 1, "sound", "")
	want("silent", "Mute Tab false")
}
