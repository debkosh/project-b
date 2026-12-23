package app_test

import (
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
