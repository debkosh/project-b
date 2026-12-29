package app

import (
	"encoding/json"
	"net/url"
	"slices"

	"projectb/engine"
	"projectb/shell"
	"projectb/sites"
	"projectb/tabs"
)

// A page's alert, confirm, prompt and leave-page question (docs/daily-driver.md): Go keeps
// each while its page waits and sends them all to every shell, which draws the one for its
// active tab and sends back the answer. The page stays held until then; the engine drops
// one whose tab navigated or closed.

// pageDialog is a dialog as the shells see it: what to show, and the labels of its buttons,
// so every shell words them alike. Cancel is "" for an alert, which has only OK.
type pageDialog struct {
	ID          engine.DialogID `json:"id"`
	Tab         engine.TabID    `json:"tab"`
	Kind        string          `json:"kind"`
	Title       string          `json:"title"`
	Message     string          `json:"message"`
	DefaultText string          `json:"defaultText"`
	OK          string          `json:"ok"`
	Cancel      string          `json:"cancel"`
	// A sign-in's: the site's own words, the host asking, for a shell to set apart, and
	// whether the password would go over a connection that isn't secure.
	Realm    string `json:"realm,omitempty"`
	Host     string `json:"host,omitempty"`
	Insecure bool   `json:"insecure,omitempty"`
	// A passkey request's step (passkeys.go).
	Passkey *passkeyStep `json:"passkey,omitempty"`
	// Sheet: it is no page's, so it has no tab, and shows over any as a bottom sheet
	// (passkeys_computer.go).
	Sheet bool `json:"sheet,omitempty"`
}

func dialogOf(d engine.Dialog) pageDialog {
	p := pageDialog{ID: d.ID, Tab: d.Tab, Kind: d.Kind, Message: d.Message, DefaultText: d.DefaultText, OK: "OK", Cancel: "Cancel"}
	switch d.Kind {
	case "signin":
		// The realm is the site's own words, so it shows as theirs, under ours.
		p.Title, p.OK = "Sign in", "Sign in"
		host := d.Origin
		if u, err := url.Parse(d.Origin); err == nil && u.Host != "" {
			host = sites.Name(u.Host)
		}
		p.Message = host + " asks for a username and password."
		if d.Reload {
			p.Message = "The proxy " + host + " asks for a username and password."
		}
		p.Realm, p.Host = d.Message, host
		// Over http the password would cross the network as it is typed.
		if u, err := url.Parse(d.Origin); err == nil && u.Scheme == "http" {
			p.Insecure = true
		}
	case "beforeunload":
		p.Title, p.Message, p.OK = "Leave site?", "Changes you made may not be saved.", "Leave"
		p.Cancel = "Stay"
		if d.Reload {
			p.Title, p.OK = "Reload site?", "Reload"
		}
	default:
		p.Title = "This page says"
		if u, err := url.Parse(d.Origin); err == nil && u.Host != "" {
			p.Title = sites.Name(u.Host) + " says"
		}
		if d.Kind == "alert" {
			p.Cancel = ""
		}
	}
	return p
}

// pageDialogs keeps the dialogs pages wait on, oldest first.
type pageDialogs struct {
	a    *App
	e    engine.Engine
	list []pageDialog
	// asked are the questions of our own among them, by their numbers, which are below 0: the
	// engine's are above.
	asked map[engine.DialogID]func(yes bool)
	last  engine.DialogID
	// The passkey requests among them, whose cards change in place (passkeys.go).
	passkeys *passkeyCards
}

func (p *pageDialogs) changed() {
	p.a.Shell.Send(map[string]any{"t": "dialogs", "dialogs": p.list})
}

func (p *pageDialogs) opened(d engine.Dialog) {
	if d.Kind == "passkey" {
		p.passkeys.opened(d)
		return
	}
	p.list = append(p.list, dialogOf(d))
	p.changed()
}

// ask puts a question of our own to the person over tab's page, drawn as a page's own is; one more
// while the tab has a question is no. Its kind is confirm, or beforeunload before the tab's page
// goes. answered runs once, with no when the tab goes.
func (p *pageDialogs) ask(d pageDialog, answered func(yes bool)) {
	if slices.ContainsFunc(p.list, func(x pageDialog) bool { return x.Tab == d.Tab }) {
		answered(false)
		return
	}
	p.last--
	d.ID = p.last
	p.asked[d.ID] = answered
	p.list = append(p.list, d)
	p.changed()
}

// answerAsked takes the answer to a question of our own, saying whether id is one.
func (p *pageDialogs) answerAsked(id engine.DialogID, yes bool) bool {
	answered := p.asked[id]
	if answered == nil {
		return false
	}
	delete(p.asked, id)
	p.drop(id)
	answered(yes)
	return true
}

// unask answers no to tab's question of ours, if it has one.
func (p *pageDialogs) unask(tab engine.TabID) {
	for _, d := range p.list {
		if d.Tab == tab && p.answerAsked(d.ID, false) {
			return
		}
	}
}

// renames is above the ids of rename's dialogs, under the engine's and the passkey sheet's: each is
// its tab's below it.
const renames = -1 << 40

// rename asks what to call tab id, in the dialog every shell draws for a page's prompt, over the
// page window w shows: a tab behind it isn't shown for that, nor woken. It takes the place of the
// last one, which may wait over a tab no longer in front.
func (p *pageDialogs) rename(w engine.WindowID, id engine.TabID) {
	t, ok := p.a.Tabs.Get(id)
	if !ok {
		return
	}
	p.dropRenames(func(pageDialog) bool { return true })
	p.list = append(p.list, pageDialog{ID: renames - engine.DialogID(id), Tab: p.a.Tabs.ActiveIn(w), Kind: "prompt", Title: "Rename tab",
		Message: "Leave it empty for the page's own title.", DefaultText: t.Label(), OK: "Rename", Cancel: "Cancel"})
	p.changed()
}

// renamed takes rename's answer. What it was called already changes nothing, and the page's own
// title is no name.
func (p *pageDialogs) renamed(id engine.TabID, name string) {
	switch t, _ := p.a.Tabs.Get(id); name {
	case t.Label():
	case t.Title:
		p.a.Tabs.Rename(id, "")
	default:
		p.a.Tabs.Rename(id, name)
	}
}

// tabClosed takes away what rename asked over a tab that closed, or about it.
func (p *pageDialogs) tabClosed(t tabs.Tab) {
	p.dropRenames(func(d pageDialog) bool { return d.Tab == t.ID || d.ID == renames-engine.DialogID(t.ID) })
}

func (p *pageDialogs) dropRenames(which func(pageDialog) bool) {
	for _, d := range slices.Clone(p.list) {
		if d.ID < renames && which(d) {
			p.drop(d.ID)
		}
	}
}

func (p *pageDialogs) kindOf(id engine.DialogID) string {
	for _, d := range p.list {
		if d.ID == id {
			return d.Kind
		}
	}
	return ""
}

// leaving says a tab's page shows its own "Leave site?".
func (p *pageDialogs) leaving(tab engine.TabID) bool {
	return slices.ContainsFunc(p.list, func(d pageDialog) bool { return d.Tab == tab && d.Kind == "beforeunload" })
}

// drop takes dialog id off the list, saying whether it was there.
func (p *pageDialogs) drop(id engine.DialogID) bool {
	delete(p.passkeys.waiting, id)
	p.passkeys.closed(id)
	for i, d := range p.list {
		if d.ID == id {
			p.list = append(p.list[:i:i], p.list[i+1:]...)
			p.changed()
			if d.Kind == "beforeunload" {
				p.showLeaving(p.a.Tabs.WindowOf(d.Tab))
			}
			return true
		}
	}
	return false
}

func (p *pageDialogs) shellPart() shell.Part {
	return shell.Part{
		Snapshot: func(into map[string]any) { into["dialogs"] = p.list },
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			if t == "answerPasskey" {
				p.passkeys.answer(msg)
				return true
			}
			if t != "answerDialog" && t != "askTabName" {
				return false
			}
			var r struct {
				ID       engine.DialogID `json:"id"`
				OK       bool            `json:"ok"`
				Text     string          `json:"text"`
				Password string          `json:"password"`
			}
			json.Unmarshal(msg, &r)
			if t == "askTabName" {
				p.rename(w, engine.TabID(r.ID))
				return true
			}
			kind := p.kindOf(r.ID)
			// A shell that draws a passkey's step as any dialog, as a phone's does, answers
			// it as one: its primary button is the step's own, and no cancels the request.
			if kind == "passkey" {
				p.passkeys.answered(r.ID, r.OK)
				return true
			}
			if p.answerAsked(r.ID, r.OK) || !p.drop(r.ID) {
				return true
			}
			if r.ID < renames {
				if r.OK {
					p.renamed(engine.TabID(renames-r.ID), r.Text)
				}
				return true
			}
			// A sign-in's text is the username.
			if kind == "signin" {
				p.e.AnswerSignIn(r.ID, r.OK, r.Text, r.Password)
			} else {
				p.e.AnswerDialog(r.ID, r.OK, r.Text)
			}
			return true
		},
	}
}

// DialogOpened shows a page's dialog. One asking whether to leave is asked because a person
// closes its tab, which may be behind another, and a shell draws the active tab's: so that tab
// becomes the active one, as in Chrome.
func (a *App) DialogOpened(d engine.Dialog) {
	a.dialogs.opened(d)
	if d.Kind == "beforeunload" {
		a.dialogs.showLeaving(a.Tabs.WindowOf(d.Tab))
	}
}

// showLeaving brings the oldest tab of window w whose page asks whether to leave to the front:
// several closed at once ask one after another, each once the one before is answered.
func (p *pageDialogs) showLeaving(w engine.WindowID) {
	for _, d := range p.list {
		if d.Kind == "beforeunload" && p.a.Tabs.WindowOf(d.Tab) == w {
			p.a.Tabs.ShowAsking(d.Tab)
			return
		}
	}
}

func (a *App) DialogClosed(id engine.DialogID) { a.dialogs.drop(id) }
