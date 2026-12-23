package app_test

import (
	"fmt"
	"testing"

	"projectb/engine"
	"projectb/workspaces"
)

// Two workspaces that share sign-ins: a tab opened by a page stays in its opener's one, and
// the storage goes only with the last of them, the one it was made for first or not.
func TestWorkspacesShareStorage(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	var home, work workspaces.Workspace
	var h, w engine.TabID
	r.e.Post(func() {
		home, _ = r.a.Workspaces.Create("Home", "0")
		work, _ = r.a.Workspaces.Create("Work", "0")
		if err := r.a.Workspaces.Share(work.ID, home.ID); err != nil {
			t.Error(err)
		}
		h, w = r.a.Tabs.CreateIn(1, home.ID), r.a.Tabs.CreateIn(1, work.ID)
		if r.e.Workspace(h) != home.ID || r.e.Workspace(w) != home.ID {
			t.Errorf("the engine has %q and %q, want both in %q", r.e.Workspace(h), r.e.Workspace(w), home.ID)
		}
		if got, _ := r.a.Tabs.Get(w); got.Workspace != work.ID {
			t.Errorf("Work's tab is in %q", got.Workspace)
		}
		opened := r.e.CreateTab(home.ID, false)
		r.a.TabOpened(w, opened, "https://opened.test/", home.ID, true, false, true)
		if got, _ := r.a.Tabs.Get(opened); got.Workspace != work.ID {
			t.Errorf("a tab Work's page opened is in %q, want Work", got.Workspace)
		}
	})
	r.e.Settle()
	r.shell(`{"t":"deleteWorkspace","workspace":"` + home.ID + `"}`)
	r.e.Settle()
	r.e.Post(func() {
		if r.a.Workspaces.Has(home.ID) || len(r.e.Erased()) != 0 {
			t.Errorf("deleting Home erased %+v; Work still uses it", r.e.Erased())
		}
		if _, ok := r.a.Tabs.Get(h); ok {
			t.Error("Home's tab stayed")
		}
		if _, ok := r.a.Tabs.Get(w); !ok || r.a.Workspaces.StorageOf(work.ID) != home.ID {
			t.Error("Work lost its tab or its storage")
		}
	})
	r.e.Settle()
	r.shell(`{"t":"deleteWorkspace","workspace":"` + work.ID + `"}`)
	r.e.Settle()
	r.e.Post(func() {
		if got := r.e.Erased(); len(got) != 1 || got[0].Workspace != home.ID {
			t.Errorf("deleting the last erased %+v", got)
		}
	})
	r.e.Settle()
}

// A link opened from its menu, in a new tab or in a workspace that shares, gets the storage
// they share, not one of the workspace's own, where it would be signed out.
func TestALinkOpensInTheSharedStorage(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	var work workspaces.Workspace
	r.onMain(func() {
		work, _ = r.a.Workspaces.Create("Work", "0")
		if err := r.a.Workspaces.Share(work.ID, ""); err != nil {
			t.Error(err)
		}
	})
	opens := func(from engine.TabID, link, item string) engine.TabID {
		t.Helper()
		r.choose(r.rightClick(`{"link":"`+link+`"}`), item)
		r.e.Settle()
		var id engine.TabID
		r.onMain(func() {
			for _, tab := range r.a.Tabs.All() {
				if tab.URL == link {
					id = tab.ID
					if tab.Workspace != work.ID || r.e.Workspace(id) != "" {
						t.Errorf("%s from tab %d opened in workspace %q, storage %q; want Work's, sharing Main's", item, from, tab.Workspace, r.e.Workspace(id))
					}
				}
			}
		})
		if id == 0 {
			t.Fatalf("%s opened no tab", item)
		}
		return id
	}
	b := opens(1, "https://b.test/", "link.workspace."+work.ID)
	r.shell(fmt.Sprintf(`{"t":"activateTab","id":%d}`, b))
	r.show(float64(b))
	opens(b, "https://c.test/", "link.newTab")
}
