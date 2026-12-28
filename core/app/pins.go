package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"projectb/engine"
	"projectb/shell"
	"projectb/tabs"
	"projectb/timeline"
)

// pinShellPart gives every shell the profile's pins in its snapshot, and takes the
// messages that pin a tab, unpin a pin and open one, name and move them, and make, name,
// open, close and remove their folders: pins are Go's, for every shell, which may draw them
// or not. A shell names a pin or folder by "pin", since "id" is a tab's number.
func (a *App) pinShellPart() shell.Part {
	return shell.Part{
		Snapshot: func(into map[string]any) { into["pins"] = a.Pins.List() },
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			var c struct {
				ID     engine.TabID `json:"id"`
				Pin    string       `json:"pin"`
				Text   string       `json:"text"`
				Folder string       `json:"folder"`
				Before string       `json:"before"`
				Closed bool         `json:"closed"`
				// Workspace is the one a pin or a tab goes to, nil for its own: Main's id is "".
				Workspace *string `json:"workspace"`
			}
			json.Unmarshal(msg, &c)
			var err error
			switch t {
			case "pinTab":
				if pin := a.pinTab(c.ID); pin != "" && (c.Folder != "" || c.Before != "") {
					err = a.movePin(pin, nil, c.Folder, c.Before)
				}
			case "movePin":
				err = a.askMovePin(w, c.Pin, c.Workspace, c.Folder, c.Before)
			case "tabToWorkspace":
				if c.Workspace != nil {
					a.tabToWorkspace(w, c.ID, *c.Workspace)
				}
			case "renamePin":
				err = a.Pins.Rename(c.Pin, c.Text)
			case "newPinFolder":
				// Around a pin, or last inside a folder.
				if p, ok := a.Pins.Get(c.Folder); ok {
					_, err = a.Pins.AddFolder(p.Workspace, newFolderName, p.ID)
				} else {
					_, err = a.Pins.Wrap(c.Pin, newFolderName)
				}
			case "closePinFolder":
				err = a.Pins.SetClosed(c.Pin, c.Closed)
			case "removePinFolder":
				err = a.Pins.RemoveFolder(c.Pin)
			case "unpin":
				a.unpin(c.Pin)
			case "openPin":
				a.openPin(w, c.Pin)
			default:
				return false
			}
			if err != nil {
				timeline.Warnf("pins: %s: %v", t, err)
			}
			return true
		},
	}
}

// newFolderName is a folder's until the person types one.
const newFolderName = "New Folder"

// askMovePin is movePin as a person asks for it. Going to another workspace, the pages open
// for the pins open again there, so those with unsaved work are asked about first.
func (a *App) askMovePin(w engine.WindowID, pin string, workspace *string, folder, before string) error {
	if p, _ := a.Pins.Get(pin); workspace == nil || *workspace == p.Workspace {
		return a.movePin(pin, workspace, folder, before)
	}
	var ids []engine.TabID
	with := a.Pins.With(pin)
	for _, t := range a.Tabs.All() {
		if t.Pin != "" && slices.Contains(with, t.Pin) {
			ids = append(ids, t.ID)
		}
	}
	a.askToWorkspace(w, ids, *workspace, "Move to %s?", "Move", func() {
		if err := a.movePin(pin, workspace, folder, before); err != nil {
			timeline.Warnf("pins: movePin: %v", err)
		}
	})
	return nil
}

// tabToWorkspace takes a tab to another workspace, once the person has agreed to lose what
// its page would.
func (a *App) tabToWorkspace(w engine.WindowID, id engine.TabID, workspace string) {
	a.askToWorkspace(w, []engine.TabID{id}, workspace, "Reopen in %s?", "Reopen", func() { a.Tabs.ToWorkspace(id, workspace) })
}

// askToWorkspace runs do, which takes tabs to another workspace, after asking about the pages
// that would lose something as they open again there (docs/split-view.md): staying, nothing
// has moved.
func (a *App) askToWorkspace(w engine.WindowID, ids []engine.TabID, workspace, title, answer string, do func()) {
	name := ""
	for _, x := range a.Workspaces.List() {
		if x.ID == workspace {
			name = quote(x.Name)
		}
	}
	ids = slices.DeleteFunc(ids, func(id engine.TabID) bool { return !a.Tabs.Reopens(id, workspace) })
	a.leavings.ask(leave{title: fmt.Sprintf(title, name), stay: "Stay", leave: answer, window: w, tabs: ids, do: do})
}

// movePin moves a pin or a folder of them, in its workspace or to another, and the tabs open
// for them with it.
func (a *App) movePin(pin string, workspace *string, folder, before string) error {
	p, _ := a.Pins.Get(pin)
	to := p.Workspace
	if workspace != nil {
		to = *workspace
	}
	if !a.Workspaces.Has(to) {
		return errors.New("no workspace " + to)
	}
	if err := a.Pins.Move(pin, to, folder, before); err != nil {
		return err
	}
	a.Tabs.ArrangePins()
	if to != p.Workspace {
		for _, q := range a.Pins.List() {
			if q.Workspace == to {
				a.Tabs.PinToWorkspace(q.ID, to)
			}
		}
	}
	return nil
}

// pinnable says whether a tab can be pinned: a web tab with an address, not pinned yet. A
// pin is a saved place, which one of our tabs and a new tab aren't.
func pinnable(t tabs.Tab) bool { return t.Page == "" && t.Pin == "" && t.URL != "" }

// pinTab pins a tab: a new pin from its address, title and icon, after its workspace's
// others, with the tab open for it. It returns the pin's id, "" for a tab it can't pin.
func (a *App) pinTab(id engine.TabID) string {
	t, _ := a.Tabs.Get(id)
	if !pinnable(t) {
		timeline.Warnf("pins: tab %d can't be pinned", id)
		return ""
	}
	p := a.Pins.Add(t.Workspace, t.URL, t.Title, t.Favicon)
	if t.Name != "" {
		a.Pins.Rename(p.ID, t.Name)
	}
	a.Tabs.Bind(id, p.ID)
	return p.ID
}

// unpin removes a pin. The tabs open for it stay, as ordinary tabs.
func (a *App) unpin(pin string) {
	if err := a.Pins.Remove(pin); err != nil {
		timeline.Warnf("pins: %v", err)
		return
	}
	a.Tabs.Unbind(pin)
}

// openPin shows window w's tab for a pin, or opens one for it there.
func (a *App) openPin(w engine.WindowID, pin string) {
	p, ok := a.Pins.Get(pin)
	if !ok || p.IsFolder {
		timeline.Warnf("pins: no pin %s", pin)
		return
	}
	if id := a.Tabs.PinIn(w, pin); id != 0 {
		a.Tabs.Activate(id)
		return
	}
	a.Tabs.OpenPin(w, p.ID, p.Workspace, p.URL)
}

// togglePin is the Pin Tab action: it pins the active tab of the window in front, or unpins
// it when it is pinned.
func (a *App) togglePin() {
	if t := a.Tabs.Active(); t.Pin != "" {
		a.unpin(t.Pin)
	} else {
		a.pinTab(t.ID)
	}
}
