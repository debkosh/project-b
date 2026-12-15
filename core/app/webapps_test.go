package app

import (
	"os"
	"testing"

	"projectb/engine"
	"projectb/tabs"
	"projectb/webapps"
)

// iconEngine is an engine that only fetches icons, when a test answers for it.
type iconEngine struct {
	engine.Engine
	url, path string
}

func (e *iconEngine) SaveImage(_ engine.TabID, url, path string, _ int) { e.url, e.path = url, path }

func offering(t *testing.T) (*webApps, *iconEngine, tabs.Tab) {
	e := &iconEngine{}
	w := &webApps{Manager: webapps.New(t.TempDir()), e: e, manifests: map[engine.TabID]engine.Manifest{}, saves: map[string]func(bool){}}
	w.manifests[7] = engine.Manifest{
		Page: "https://recipes.example/soup", ID: "https://recipes.example/", Name: "Recipes",
		Start: "https://recipes.example/", StartGiven: true, Scope: "https://recipes.example/", Display: "standalone",
		Icons: []engine.ManifestIcon{{URL: "https://recipes.example/512.png", Size: 512, Plain: true}},
	}
	return w, e, tabs.Tab{ID: 7, URL: "https://recipes.example/soup", Workspace: "ab12"}
}

func TestAPageIsInstalledInItsWorkspaceOnceItsIconIsThere(t *testing.T) {
	w, e, tab := offering(t)
	var got *webapps.App
	w.install(tab, "Cooking", func(a webapps.App, ok bool) {
		if ok {
			got = &a
		}
	})
	if got != nil || e.url != "https://recipes.example/512.png" {
		t.Fatalf("installed %v before its icon %q came", got, e.url)
	}
	w.imageSaved(e.path, true)
	if got == nil || got.Name != "Cooking" || got.Workspace != "ab12" {
		t.Fatalf("installed %+v", got)
	}
	if _, has, ok := w.offer(tab); !ok || has == nil || has.ID != got.ID {
		t.Fatalf("the page's app is %v", has)
	}
	// Another workspace has logins of its own, so an app of its own.
	tab.Workspace = ""
	if _, has, ok := w.offer(tab); !ok || has != nil {
		t.Fatalf("Main has %v", has)
	}
	w.removeWorkspace("ab12")
	if len(w.List()) != 0 {
		t.Fatal("the deleted workspace's app stayed")
	}
}

func TestAnAppWithNoIconIsNotInstalled(t *testing.T) {
	w, e, tab := offering(t)
	told := false
	w.install(tab, "", func(_ webapps.App, ok bool) { told = !ok })
	w.imageSaved(e.path, false)
	if !told || len(w.List()) != 0 {
		t.Fatalf("told %v, listed %v", told, w.List())
	}
	if _, err := os.Stat(e.path); err == nil {
		t.Fatal("an icon was left")
	}
}
