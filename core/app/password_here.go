package app

import (
	"encoding/json"

	"projectb/engine"
	"projectb/passwords"
	"projectb/shell"
	"projectb/sites"
	"projectb/tabs"
	"projectb/timeline"
)

// The site's saved passwords at the key in the address field (docs/password-autofill.md, "The
// key, its panel and editing"): how many logins each tab's site has, by the fill list's own
// rule (passwords.Manager.Matching), and the panel a press on the key opens, a row per login
// with Show and Copy. Show and Copy are Settings' own (password_settings.go), behind the same
// check of the person, which holds for the window's panel while it stays open. Nothing here
// fills the page.
//
// What the shell hears: sitePasswords {sitePasswords}, how many logins each tab's site has,
// by tab id, only the tabs with one or more; the snapshot has it too. What it says:
// sitePasswordsList {tab}, answered to it alone with sitePasswordsList {sitePasswordsList:
// {tab, site, logins: [{id, username, savedFor}], check}}, with no password; sitePasswordShow
// {tab, login}, answered with sitePasswordShown {id, password | error, heldUntil};
// sitePasswordCopy {tab, login}, which puts the password on the clipboard here and is answered
// with sitePasswordCopied {id, error?, heldUntil}; and sitePasswordsClosed, the panel closed.

// sitePasswordRow is one login of the panel: no password.
type sitePasswordRow struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	// SavedFor is the host it was saved for, when it is another host of the same site.
	SavedFor string `json:"savedFor,omitempty"`
}

// startSitePasswords keeps each tab's count and answers the panel.
func (a *App) startSitePasswords(e engine.Engine) {
	// counts is what the shells have. saved is every login, without its password, read off
	// the main thread at start and after each change, so that a tab going to another page is
	// counted from it here, with no read of the store: a tab changes often, up to the moment
	// the app quits and its store has closed.
	counts := map[engine.TabID]int{}
	var saved []passwords.Login
	recount := func(list []tabs.Tab) {
		changed := false
		for _, t := range list {
			n := len(passwords.MatchingAmong(saved, sites.Origin(t.URL)))
			if counts[t.ID] == n {
				continue
			}
			if n == 0 {
				delete(counts, t.ID)
			} else {
				counts[t.ID] = n
			}
			changed = true
		}
		if changed {
			a.Shell.Send(map[string]any{"t": "sitePasswords", "sitePasswords": counts})
		}
	}
	read := func() {
		go func() {
			all, err := a.Passwords.List()
			if err != nil {
				timeline.Errorf("passwords: %v", err)
				return
			}
			e.Post(func() {
				saved = all
				recount(a.Tabs.All())
			})
		}()
	}
	at := map[engine.TabID]string{}
	a.Tabs.OnChanged(func(t tabs.Tab) {
		if was, ok := at[t.ID]; !ok || was != t.URL {
			at[t.ID] = t.URL
			recount([]tabs.Tab{t})
		}
	})
	a.Tabs.OnClosed(func(t tabs.Tab) {
		delete(at, t.ID)
		if _, ok := counts[t.ID]; ok {
			delete(counts, t.ID)
			a.Shell.Send(map[string]any{"t": "sitePasswords", "sitePasswords": counts})
		}
	})
	a.Passwords.OnChanged(read)
	read()

	// The check that holds: for the panel in one window, until a time.
	var hold checkHold[engine.WindowID]
	// matching is the tab's site's logins, when the tab is in window w; done runs on the main
	// thread, with nil for a tab of another window or one gone.
	matching := func(w engine.WindowID, tab engine.TabID, done func(origin string, logins []passwords.Match)) {
		t, ok := a.Tabs.Get(tab)
		if !ok || a.Tabs.WindowOf(tab) != w {
			done("", nil)
			return
		}
		origin := sites.Origin(t.URL)
		go func() {
			logins, err := a.Passwords.Matching(origin)
			if err != nil {
				timeline.Errorf("passwords: %v", err)
			}
			e.Post(func() { done(origin, logins) })
		}()
	}
	a.Shell.AddPart(shell.Part{
		Snapshot: func(into map[string]any) { into["sitePasswords"] = counts },
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			var c struct {
				Tab engine.TabID `json:"tab"`
				// Login is a login's id: the shell's own commands take "id" as a number.
				Login string `json:"login"`
			}
			switch t {
			case "sitePasswordsList":
				// The panel opening, or asking again: it starts with no check held.
				json.Unmarshal(msg, &c)
				hold.release(w)
				matching(w, c.Tab, func(origin string, logins []passwords.Match) {
					if origin == "" {
						return
					}
					rows := []sitePasswordRow{}
					for _, l := range logins {
						rows = append(rows, sitePasswordRow{ID: l.ID, Username: l.Username, SavedFor: l.SavedFor})
					}
					a.Shell.SendTo(w, map[string]any{"t": "sitePasswordsList", "sitePasswordsList": map[string]any{
						"tab": c.Tab, "site": siteOfOrigin(origin), "logins": rows, "check": a.System.CanVerifyPerson()}})
				})
			case "sitePasswordsClosed":
				hold.release(w)
			case "sitePasswordShow", "sitePasswordCopy":
				// Only a login of the site the tab is on now, and only for its own window: the
				// panel opens no other. The answer goes to the window that asked alone; a
				// password goes on the clipboard as a secret, and never to the shell for a copy.
				json.Unmarshal(msg, &c)
				answer := map[string]any{"t": "sitePasswordShown", "id": c.Login}
				if t == "sitePasswordCopy" {
					answer["t"] = "sitePasswordCopied"
				}
				reply := func(password string, err error) {
					answer["heldUntil"] = hold.until(w)
					switch {
					case err != nil:
						answer["error"] = passwordWhy(err)
					case t == "sitePasswordCopy":
						a.System.CopySecret(password)
					default:
						answer["password"] = password
					}
					a.Shell.SendTo(w, answer)
				}
				matching(w, c.Tab, func(_ string, logins []passwords.Match) {
					for _, l := range logins {
						if l.ID == c.Login {
							hold.open(a, e, w, c.Login, reply)
							return
						}
					}
					reply("", passwords.ErrNone)
				})
			default:
				return false
			}
			return true
		},
	})
}
