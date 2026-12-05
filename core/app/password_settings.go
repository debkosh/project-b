package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"projectb/engine"
	"projectb/keys"
	"projectb/passwords"
	"projectb/settings"
	"projectb/sites"
	"projectb/system"
	"projectb/timeline"
)

// Settings' Passwords (docs/passwords.md): how many there are, on its row under Privacy, and
// its list page, a row per saved login with its site and username. Neither is sealed, so the
// list asks the person nothing. A password is: Show and Copy have the device check the
// person first, once for the page: the check holds for passwordCheckHolds while that page
// stays open, and is asked again after it, or once the page was closed or opened anew. Show
// hands the asking page the password; Copy puts it on the clipboard here, and the page never
// has it. Where the OS has no check of the person, Linux, Show and Copy ask none and nothing
// holds: opening the password asks the keyring for the device key, which the desktop has the
// person unlock (Sudipta, 2026-11-24: "in linux we can just show them the passwords if the
// keyring is not unlocks ask for it and thats it").

// passwordCheckHolds is how long the device's check holds for the Passwords page that asked
// it. Sudipta, 2026-11-20: "we should ask it once while on the screen and ask again either
// after sometime say 5mins or if that place is closed". Firefox's saved logins hold a check
// five minutes too; Chrome's settings hold it one.
var passwordCheckHolds = 5 * time.Minute

// checkHold is the device's check of the person holding for the one place that last passed
// it, until a time: a Passwords page by its tab, or a window's panel of a site's passwords
// by its window (password_here.go). Read and set on the main thread alone. A tab's id is
// never another tab's, nor a window's another window's, so a closed one's hold opens
// nothing.
type checkHold[K comparable] struct {
	at   K
	ends time.Time
}

func (h *checkHold[K]) holds(k K) bool { return k == h.at && time.Now().Before(h.ends) }

// release ends k's hold, when it has one.
func (h *checkHold[K]) release(k K) {
	if k == h.at {
		h.ends = time.Time{}
	}
}

// until is when the hold for k ends, Unix milliseconds, for the page to hide what it shows
// then; 0 with none.
func (h *checkHold[K]) until(k K) int64 {
	if !h.holds(k) {
		return 0
	}
	return h.ends.UnixMilli()
}

// open is a password for k: with no check while one holds for it, and a check that passed
// holding from then; an OS with no check has nothing to hold. done runs on the main thread.
func (h *checkHold[K]) open(a *App, e engine.Engine, k K, id string, done func(password string, err error)) {
	ctx := context.Background()
	held := h.holds(k)
	if held {
		ctx = passwords.Checked(ctx)
	}
	go func() {
		password, err := a.Passwords.Password(ctx, id)
		e.Post(func() {
			if err == nil && !held && a.System.CanVerifyPerson() {
				h.at, h.ends = k, time.Now().Add(passwordCheckHolds)
			}
			done(password, err)
		})
	}()
}

// passwordWhy is why a password didn't open, as the pages word it.
func passwordWhy(err error) string {
	switch {
	case errors.Is(err, passwords.ErrDenied), errors.Is(err, passwords.ErrCancelled):
		return "denied"
	case errors.Is(err, passwords.ErrNoScreenLock):
		return "noScreenLock"
	case errors.Is(err, passwords.ErrNotHere):
		return "notHere"
	case errors.Is(err, keys.ErrKeyring):
		return "keyring"
	case errors.Is(err, passwords.ErrNone):
		return "gone"
	case errors.Is(err, passwords.ErrTaken):
		return "taken"
	case errors.Is(err, passwords.ErrNoPassword):
		return "empty"
	}
	timeline.Errorf("passwords: %v", err)
	return "failed"
}

// passwordRow is one row of Settings' Passwords.
type passwordRow struct {
	ID string `json:"id"`
	// Site is the origin's host, with its port when it has one; Origin the whole of it.
	Site     string `json:"site"`
	Origin   string `json:"origin"`
	Username string `json:"username"`
	// Created is when it was saved, Unix milliseconds.
	Created int64 `json:"created"`
}

// checkForPassword is the device's check before a password is shown or copied, as the
// passkeys' is before one is used. An OS with no check of the person passes at once.
func checkForPassword(sys system.System, post func(func())) passwords.Verify {
	return func(ctx context.Context, origin string) error {
		if !sys.CanVerifyPerson() {
			return nil
		}
		site := siteOfOrigin(origin)
		got := make(chan system.Verdict, 1)
		var cancel func()
		post(func() {
			cancel = sys.VerifyPerson(system.PersonCheck{Reason: "show your password for " + site, Title: "Show your password", Subtitle: site}, func(v system.Verdict) { got <- v })
		})
		select {
		case v := <-got:
			switch v {
			case system.Verified:
				return nil
			case system.NoScreenLock:
				return passwords.ErrNoScreenLock
			}
			return passwords.ErrDenied
		case <-ctx.Done():
			// Posted after the asking, so cancel is set by now.
			post(func() { cancel() })
			return passwords.ErrCancelled
		}
	}
}

// siteOfOrigin is the name an origin's host shows by (sites.Name), with its port when it
// has one.
func siteOfOrigin(origin string) string {
	if u, err := url.Parse(origin); err == nil && u.Host != "" {
		return sites.Name(u.Host)
	}
	return origin
}

func (a *App) passwordSettingsPart(e engine.Engine) settings.Part {
	// The count is read off the main thread and kept: at start, and after each change.
	count := 0
	recount := func() {
		go func() {
			n, err := a.Passwords.Total()
			if err != nil {
				timeline.Errorf("passwords: %v", err)
				return
			}
			e.Post(func() {
				if n != count {
					count = n
					a.Settings.Send(map[string]any{"t": "passwordCount", "passwordCount": n})
				}
			})
		}()
	}
	// list sends the page every saved login.
	list := func() {
		go func() {
			all, err := a.Passwords.List()
			if err != nil {
				timeline.Errorf("passwords: %v", err)
			}
			rows := []passwordRow{}
			for _, l := range all {
				rows = append(rows, passwordRow{ID: l.ID, Site: siteOfOrigin(l.Origin), Origin: l.Origin, Username: l.Username, Created: l.Created})
			}
			// The sites a person said never to offer to save on, for them to take one off.
			never := []map[string]string{}
			sites, err := a.Passwords.NeverSites()
			if err != nil {
				timeline.Errorf("passwords: %v", err)
			}
			for _, origin := range sites {
				never = append(never, map[string]string{"origin": origin, "site": siteOfOrigin(origin)})
			}
			e.Post(func() { a.Settings.Send(map[string]any{"t": "passwords", "passwords": rows, "never": never}) })
		}()
	}
	a.Passwords.OnChanged(func() {
		recount()
		list()
	})
	recount()
	// The check that holds: for the page in one tab, until a time.
	var hold checkHold[engine.TabID]
	return settings.Part{
		Snapshot: func(into map[string]any) {
			into["passwordCount"] = count
			// Whether Show and Copy have the device check the person, for the page's words.
			into["passwordCheck"] = a.System.CanVerifyPerson()
		},
		Handle: func(tab engine.TabID, t string, msg []byte) bool {
			var c struct {
				ID     string `json:"id"`
				Origin string `json:"origin"`
				What   string `json:"what"`
				// Fresh is the page's first asking for the list, as it opens.
				Fresh bool `json:"fresh"`
			}
			switch t {
			case "passwordsList":
				// A page that opens starts with no check held, whatever its tab held before.
				json.Unmarshal(msg, &c)
				if c.Fresh {
					hold.release(tab)
				}
				list()
			case "passwordsClosed":
				// The page was left: its check holds no more.
				hold.release(tab)
			case "passwordShow":
				// The answer goes to the page that asked alone.
				json.Unmarshal(msg, &c)
				hold.open(a, e, tab, c.ID, func(password string, err error) {
					answer := map[string]any{"t": "passwordShown", "id": c.ID, "heldUntil": hold.until(tab)}
					if err != nil {
						answer["error"] = passwordWhy(err)
					} else {
						answer["password"] = password
					}
					a.Settings.SendTo(tab, answer)
				})
			case "passwordCopy":
				// What is "password", after the device's check, or "username". Go puts it on the
				// clipboard, a password as a secret (system.CopySecret): it never goes to the
				// page for a copy.
				json.Unmarshal(msg, &c)
				answer := map[string]any{"t": "passwordCopied", "id": c.ID, "what": c.What}
				if c.What == "username" {
					go func() {
						l, err := a.Passwords.Get(c.ID)
						e.Post(func() {
							if err != nil {
								answer["error"] = passwordWhy(err)
							} else {
								e.WriteClipboard(l.Username)
							}
							a.Settings.SendTo(tab, answer)
						})
					}()
					break
				}
				hold.open(a, e, tab, c.ID, func(password string, err error) {
					answer["heldUntil"] = hold.until(tab)
					if err != nil {
						answer["error"] = passwordWhy(err)
					} else {
						// A password goes on the clipboard marked as a secret, so what keeps or
						// shows the clipboard's history leaves it out.
						a.System.CopySecret(password)
					}
					a.Settings.SendTo(tab, answer)
				})
			case "passwordNeverRemove":
				// A site taken off the list of those never offered on: it is offered on again.
				json.Unmarshal(msg, &c)
				go func() {
					if err := a.Passwords.Allow(c.Origin); err != nil {
						timeline.Errorf("passwords: %v", err)
					}
				}()
			case "passwordDelete":
				json.Unmarshal(msg, &c)
				go func() {
					if err := a.Passwords.Delete(c.ID); err != nil {
						timeline.Errorf("passwords: %v", err)
					}
				}()
			default:
				return false
			}
			return true
		},
	}
}
