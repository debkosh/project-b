package sites

import (
	"reflect"
	"testing"

	"github.com/debkosh/project-b/oskit/media"
)

// A site's camera, allowed, still needs the OS's own permission: the OS is asked then, and its
// yes gives the page the device.
func TestTheOSIsAskedWhenAnAllowedSiteFirstNeedsTheCamera(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	os := media.NewFake()
	m.UseOS(os, "android")
	m.Set("https://meet.test", Camera, Allow)
	m.Set("https://meet.test", Microphone, Allow)
	ask(m, 1, 1, "https://meet.test", true, Camera, Microphone)
	if got[1] != nil || !reflect.DeepEqual(os.Asked(), [][]string{{Camera, Microphone}}) {
		t.Fatalf("answered %v, the OS asked %v; want it asked first", got[1], os.Asked())
	}
	os.Answer(Camera, Microphone)
	want(t, got, 1, G, G)
	// Allowed now, the OS isn't asked again.
	ask(m, 2, 1, "https://meet.test", true, Camera)
	want(t, got, 2, G)
	if len(os.Asked()) != 1 {
		t.Fatalf("the OS asked again: %v", os.Asked())
	}
}

// The OS's no is a prompt of its own on the tab, the page's request waiting: Settings opens
// the OS's settings and keeps it, and back in front with the OS now allowing, the page gets the
// device.
func TestTheOSsNoIsAPromptThatSettingsCanTurnIntoAYes(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	os := media.NewFake()
	m.UseOS(os, "macos")
	m.Set("https://meet.test", Camera, Allow)
	ask(m, 1, 1, "https://meet.test", true, Camera)
	os.Answer()
	p := m.Prompts()
	if len(p) != 1 || p[0].OS != "macos" || !reflect.DeepEqual(p[0].Kinds, []string{Camera}) || got[1] != nil {
		t.Fatalf("prompts %+v, answered %v", p, got[1])
	}
	m.Answer(p[0].ID, Settings)
	if !reflect.DeepEqual(os.Opened(), []string{Camera}) || len(m.Prompts()) != 1 {
		t.Fatalf("opened %v, prompts %v", os.Opened(), m.Prompts())
	}
	m.Returned()
	if len(m.Prompts()) != 1 {
		t.Fatal("back with the OS still saying no, the prompt went")
	}
	os.Set(Camera, true)
	m.Returned()
	want(t, got, 1, G)
	if len(m.Prompts()) != 0 {
		t.Fatal("the prompt stayed")
	}
	if m.sites["https://meet.test"][Camera] != Allow {
		t.Fatal("the site's own setting changed")
	}
}

// Not now denies the page, and the OS's no is answered with no prompt on that tab's page until
// it leaves it; the site's setting stays.
func TestNotNowDeniesAndKeepsQuietUntilTheTabLeavesThePage(t *testing.T) {
	m, tabs, got := setup(t, t.TempDir())
	os := media.NewFake()
	m.UseOS(os, "android")
	m.Set("https://meet.test", Camera, Allow)
	ask(m, 1, 1, "https://meet.test", true, Camera)
	os.Answer()
	m.Answer(m.Prompts()[0].ID, Dismiss)
	want(t, got, 1, D)
	ask(m, 2, 1, "https://meet.test", true, Camera)
	want(t, got, 2, D)
	if len(m.Prompts()) != 0 || len(os.Asked()) != 1 {
		t.Fatalf("prompts %v, the OS asked %v", m.Prompts(), os.Asked())
	}
	tabs[1] = "https://meet.test/other"
	m.TabChanged(1, tabs[1])
	ask(m, 3, 1, "https://meet.test", true, Camera)
	os.Answer()
	if p := m.Prompts(); len(p) != 1 || p[0].OS == "" {
		t.Fatalf("on another page the OS's no is a prompt again: %v", p)
	}
	if m.sites["https://meet.test"][Camera] != Allow {
		t.Fatal("the site's own setting changed")
	}
}

// A tab that leaves the page or closes while the OS's prompt waits answers the page denied.
func TestTheOSsPromptGoesWithItsPage(t *testing.T) {
	m, tabs, got := setup(t, t.TempDir())
	os := media.NewFake()
	m.UseOS(os, "android")
	m.Set("https://meet.test", Microphone, Allow)
	ask(m, 1, 1, "https://meet.test", true, Microphone)
	os.Answer()
	tabs[1] = "https://elsewhere.test/"
	m.TabChanged(1, tabs[1])
	want(t, got, 1, D)
	if len(m.Prompts()) != 0 {
		t.Fatal("the prompt stayed")
	}
}

// A site the person blocked, or one still asking, never reaches the OS.
func TestOnlyAGrantedKindIsCheckedWithTheOS(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	os := media.NewFake()
	m.UseOS(os, "android")
	m.Set("https://meet.test", Camera, Block)
	ask(m, 1, 1, "https://meet.test", true, Camera)
	want(t, got, 1, D)
	if len(os.Asked()) != 0 {
		t.Fatalf("the OS was asked for a blocked site: %v", os.Asked())
	}
}

// Chromium drops a request for the location as its page is hidden and makes it again as the page
// is back. The question still waits then: the second request joins it, asks the OS nothing, and
// has the answer.
func TestTheSameRequestAgainJoinsTheOneThatWaits(t *testing.T) {
	const site = "https://map.test"
	start := func(t *testing.T) (*Manager, fakeTabs, answers, *media.Fake) {
		m, tabs, got := setup(t, t.TempDir())
		os := media.NewFake()
		m.UseOS(os, "android")
		return m, tabs, got, os
	}
	refused := func(t *testing.T) (*Manager, answers, *media.Fake) {
		m, _, got, os := start(t)
		m.Set(site, Location, Allow)
		ask(m, 1, 1, site, true, Location)
		os.Answer()
		m.Answer(m.Prompts()[0].ID, Settings)
		ask(m, 2, 1, site, true, Location)
		if len(os.Asked()) != 1 || len(m.Prompts()) != 1 || got[2] != nil {
			t.Fatalf("back from the settings: the OS asked %v, prompts %v, answered %v", os.Asked(), m.Prompts(), got[2])
		}
		return m, got, os
	}
	t.Run("the OS still says no, and Not now", func(t *testing.T) {
		m, got, _ := refused(t)
		m.Returned()
		m.Answer(m.Prompts()[0].ID, Dismiss)
		want(t, got, 1, D)
		want(t, got, 2, D)
	})
	t.Run("turned on in the OS's settings", func(t *testing.T) {
		m, got, os := refused(t)
		os.Set(Location, true)
		m.Returned()
		want(t, got, 1, G)
		want(t, got, 2, G)
		ask(m, 3, 1, site, true, Location)
		want(t, got, 3, G)
	})
	t.Run("the site's own question, dismissed once", func(t *testing.T) {
		m, _, got, _ := start(t)
		ask(m, 1, 1, site, true, Location)
		ask(m, 2, 1, site, true, Location)
		m.Answer(m.Prompts()[0].ID, Dismiss)
		want(t, got, 1, A)
		want(t, got, 2, A)
		if len(m.Prompts()) != 0 {
			t.Fatal("the same question came again")
		}
		ask(m, 3, 1, site, true, Location)
		if len(m.Prompts()) != 1 {
			t.Fatal("asked later, the page has no question")
		}
	})
	t.Run("behind another question", func(t *testing.T) {
		m, _, got, _ := start(t)
		ask(m, 1, 1, site, true, Notifications)
		ask(m, 2, 1, site, true, Location)
		ask(m, 3, 1, site, true, Location)
		m.Answer(m.Prompts()[0].ID, Block)
		m.Answer(m.Prompts()[0].ID, Block)
		want(t, got, 2, D)
		want(t, got, 3, D)
	})
	t.Run("another page's is its own", func(t *testing.T) {
		m, tabs, got, os := start(t)
		m.Set(site, Location, Allow)
		ask(m, 1, 1, site, true, Location)
		tabs[1] = site + "/other"
		m.TabChanged(1, tabs[1])
		m.Committed(1, tabs[1])
		ask(m, 2, 1, site, true, Location)
		if len(os.Asked()) != 2 {
			t.Fatalf("the OS asked %v", os.Asked())
		}
		os.Answer()
		want(t, got, 1, D)
		if got[2] != nil {
			t.Fatalf("the new page has the last one's answer: %v", got[2])
		}
	})
	t.Run("the page loaded again asks for itself", func(t *testing.T) {
		m, tabs, got, _ := start(t)
		ask(m, 1, 1, site, true, Location)
		m.TabChanged(1, tabs[1])
		m.Committed(1, tabs[1])
		ask(m, 2, 1, site, true, Location)
		m.Answer(m.Prompts()[0].ID, Dismiss)
		want(t, got, 1, A)
		if got[2] != nil || len(m.Prompts()) != 1 {
			t.Fatalf("answered %v, prompts %v; want its own question", got[2], m.Prompts())
		}
	})
	t.Run("another site's in the page, and another tab's", func(t *testing.T) {
		m, tabs, got, _ := start(t)
		tabs[2] = tabs[1]
		ask(m, 1, 1, site, true, Location)
		ask(m, 2, 1, "https://frame.test", true, Location)
		ask(m, 3, 2, site, true, Location)
		m.Answer(m.Prompts()[0].ID, Dismiss)
		want(t, got, 1, A)
		if got[2] != nil || got[3] != nil || len(m.Prompts()) != 2 {
			t.Fatalf("answered %v and %v, prompts %v; want a question each", got[2], got[3], m.Prompts())
		}
	})
	t.Run("the tab goes, and the question with it", func(t *testing.T) {
		m, _, got, _ := start(t)
		ask(m, 1, 1, site, true, Location)
		ask(m, 2, 1, site, true, Location)
		m.TabClosed(1)
		want(t, got, 1, A)
		want(t, got, 2, A)
		if len(m.Prompts()) != 0 || len(m.asked) != 0 {
			t.Fatalf("prompts %v, unanswered %v", m.Prompts(), m.asked)
		}
	})
}
