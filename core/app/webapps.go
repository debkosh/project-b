package app

import (
	"projectb/engine"
	"projectb/tabs"
	"projectb/timeline"
	"projectb/webapps"
)

// Sites installed as apps (docs/web-apps.md): what the page each tab shows offers, and
// installing it, with its icon fetched as the page would.

// webApps is the installed sites beside what the open pages offer.
type webApps struct {
	*webapps.Manager
	e engine.Engine
	// manifests are the manifests of the pages the tabs show, those that name one.
	manifests map[engine.TabID]engine.Manifest
	// saves wait on the icon being fetched to each path.
	saves map[string]func(ok bool)
}

func (a *App) startWebApps(e engine.Engine, dir string) {
	a.WebApps = &webApps{Manager: webapps.New(dir), e: e, manifests: map[engine.TabID]engine.Manifest{}, saves: map[string]func(bool){}}
	a.Tabs.OnClosed(func(t tabs.Tab) { delete(a.WebApps.manifests, t.ID) })
}

// ManifestChanged keeps the manifest of the page a tab shows, or forgets its last page's.
func (a *App) ManifestChanged(tab engine.TabID, m engine.Manifest) {
	if _, ok := a.Tabs.Get(tab); !ok || m.ID == "" {
		delete(a.WebApps.manifests, tab)
		return
	}
	a.WebApps.manifests[tab] = m
}

// offer is the app the page a tab shows offers, and whether it offers one. installed is the
// app itself once the tab's workspace has it.
func (w *webApps) offer(t tabs.Tab) (m engine.Manifest, installed *webapps.App, ok bool) {
	m, ok = w.manifests[t.ID]
	if !ok || !webapps.Installable(m) {
		return engine.Manifest{}, nil, false
	}
	if a, has := w.Installed(m.ID, t.Workspace); has {
		installed = &a
	}
	return m, installed, true
}

// install makes the page a tab shows an app called name, in the tab's workspace, and runs
// done with it once its icon is there. One whose icon can't be fetched isn't installed, as
// the system has nothing to show for it. Nothing happens for a page that offers none, or
// whose app the workspace has.
func (w *webApps) install(t tabs.Tab, name string, done func(a webapps.App, ok bool)) {
	m, installed, ok := w.offer(t)
	if !ok || installed != nil {
		return
	}
	a := w.Install(m, t.Workspace, name)
	path := w.IconPath(a.ID)
	w.saves[path] = func(ok bool) {
		if !ok {
			timeline.Warnf("webapps: %s has no icon at %s, so it isn't installed", a.Name, webapps.IconOf(m))
			w.Remove(a.ID)
		}
		done(a, ok)
	}
	w.e.SaveImage(t.ID, webapps.IconOf(m), path, 0)
}

// imageSaved runs what waited on the icon at path.
func (w *webApps) imageSaved(path string, ok bool) {
	if done := w.saves[path]; done != nil {
		delete(w.saves, path)
		done(ok)
	}
}

// removeWorkspace takes a deleted workspace's apps away, whose logins went with it.
func (w *webApps) removeWorkspace(id string) {
	for _, a := range w.List() {
		if a.Workspace == id {
			w.Remove(a.ID)
		}
	}
}
