package app

import (
	"projectb/engine"
)

// downloadAgain holds a page's download of a file the list already has, running or done
// with its file there, and asks the person first (docs/daily-driver.md, "Downloaded
// already"): Open, or Show for a running one, which saves nothing again, or Download
// again, which saves a numbered copy as before. The question is the tab's prompt card, the
// one a site's permission uses, so every shell draws it where it draws those.
type downloadAgain struct {
	e engine.Engine
	// asking are the held downloads, oldest first.
	asking []*againPrompt
}

// againPrompt is one held download, as the shells get it among the permission prompts:
// kinds ["download-again"] and again, which says what is there already.
type againPrompt struct {
	ID     engine.DownloadID `json:"id"`
	Tab    engine.TabID      `json:"tab"`
	Origin string            `json:"origin"`
	Kinds  []string          `json:"kinds"`
	Again  againWhat         `json:"again"`

	req engine.DownloadRequest
	// prior is the list's id of the download it repeats.
	prior int
}

// againWhat is the download already in the list: its file's name, and whether it is still
// running.
type againWhat struct {
	Name    string `json:"name"`
	Running bool   `json:"running"`
}

// holdRepeat says whether a page's new download repeats one in the list, and if so keeps it
// waiting and asks.
func (a *App) holdRepeat(r engine.DownloadRequest) bool {
	if a.again == nil {
		return false
	}
	prior := a.Downloads.Earlier(r)
	if prior == nil {
		return false
	}
	a.again.asking = append(a.again.asking, &againPrompt{ID: r.ID, Tab: r.Tab, Kinds: []string{"download-again"},
		Again: againWhat{Name: prior.Name, Running: prior.State == "progress"}, req: r, prior: prior.ID})
	a.sendPrompts()
	return true
}

// answerAgain takes the person's answer to a held download: "again" saves it, "open" opens
// the file there already, "show" opens the Downloads page, and "dismiss" (Escape, or its
// tab closing) drops it. Only "again" saves anything.
func (a *App) answerAgain(id engine.DownloadID, choice string) {
	if a.again == nil {
		return
	}
	var p *againPrompt
	for i, x := range a.again.asking {
		if x.ID == id {
			p = x
			a.again.asking = append(a.again.asking[:i:i], a.again.asking[i+1:]...)
			break
		}
	}
	if p == nil {
		return
	}
	t := engine.DownloadTarget{}
	switch choice {
	case "again":
		t = a.downloadTarget(p.req)
	case "open":
		a.Downloads.Act(p.prior, "open")
	case "show":
		if w := a.Tabs.WindowOf(p.Tab); w != 0 {
			a.Tabs.OpenPage(w, "downloads")
		}
	}
	a.again.e.TargetDownload(id, t)
	a.sendPrompts()
}

// againClosed drops the held downloads of the tabs that have closed.
func (a *App) againClosed() {
	if a.again == nil {
		return
	}
	for _, p := range append([]*againPrompt{}, a.again.asking...) {
		if _, ok := a.Tabs.Get(p.Tab); !ok {
			a.answerAgain(p.ID, "dismiss")
		}
	}
}

// permissionPrompts is what the shells get as state.permissionPrompts: each site's prompt,
// and on each tab with none, the oldest of its held downloads, one per tab.
func (a *App) permissionPrompts() []any {
	out := []any{}
	busy := map[engine.TabID]bool{}
	for _, p := range a.Sites.Prompts() {
		out = append(out, p)
		busy[p.Tab] = true
	}
	if a.again != nil {
		for _, p := range a.again.asking {
			if !busy[p.Tab] {
				out = append(out, p)
				busy[p.Tab] = true
			}
		}
	}
	return out
}

// sendPrompts tells every shell the prompts now.
func (a *App) sendPrompts() {
	a.Shell.Send(map[string]any{"t": "permissionPrompts", "permissionPrompts": a.permissionPrompts()})
}
