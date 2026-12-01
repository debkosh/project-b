package app_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/debkosh/project-b/browserdata"

	"projectb/engine"
	"projectb/passwords"
)

// The key in the address field: sitePasswords has how many logins each tab's site has, by
// the fill list's rule, following the tab's address and the logins saved and deleted, and
// the snapshot has it too. The panel's list, sitePasswordsList, holds no password; Show has
// the device check the person once while the panel stays open, until it closes or asks for
// the list anew; Copy puts the password on the clipboard as a secret; and a login of another
// site, or a tab of another window, opens nothing.
func TestTheSitesSavedPasswordsAtTheKey(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.a.Passwords.Import([]browserdata.Login{
		{Origin: "https://shop.example.com", Username: "asha@example.org", Password: "correct horse"},
		{Origin: "https://accounts.example.com", Username: "asha.work", Password: "tulip-Harbor-42-violet"},
		{Origin: "https://mail.example.org", Username: "asha@example.org", Password: "elsewhere"},
	})
	// The count comes as the tab's address changes, while its page may still load.
	tab := r.activeTab()
	navigate := func(address string) { r.shell(`{"t":"navigate","text":"` + address + `"}`) }
	navigate("https://shop.example.com/account")
	key := fmt.Sprint(tab)
	counted := func(want int) {
		t.Helper()
		r.waitFor(func(m map[string]any) bool {
			if m["t"] != "sitePasswords" {
				return false
			}
			n, ok := m["sitePasswords"].(map[string]any)[key]
			return want == 0 && !ok || n == float64(want)
		})
	}
	counted(2)
	navigate("https://news.example.net/")
	counted(0)
	navigate("https://shop.example.com/sign-in")
	counted(2)
	r.a.Passwords.Import([]browserdata.Login{{Origin: "https://shop.example.com", Username: "second", Password: "another"}})
	counted(3)

	// The panel's list: the site, each login with no password, the one of another host of
	// the site said to be saved for it, and that the device checks the person.
	r.shell(`{"t":"sitePasswordsList","tab":` + key + `}`)
	list := r.waitFor(func(m map[string]any) bool { return m["t"] == "sitePasswordsList" })["sitePasswordsList"].(map[string]any)
	logins := list["logins"].([]any)
	if list["site"] != "shop.example.com" || list["tab"] != float64(tab) || list["check"] != true || len(logins) != 3 ||
		logins[2].(map[string]any)["savedFor"] != "accounts.example.com" || logins[2].(map[string]any)["username"] != "asha.work" {
		t.Fatalf("the list: %v", list)
	}
	if s := toJSON(list); strings.Contains(s, "correct horse") || strings.Contains(s, "password") {
		t.Fatalf("the list holds a password: %s", s)
	}
	var id, second string
	for _, l := range logins {
		switch l.(map[string]any)["username"] {
		case "asha@example.org":
			id = l.(map[string]any)["id"].(string)
		case "second":
			second = l.(map[string]any)["id"].(string)
		}
	}
	if n := len(r.sys.Checks()); n != 0 {
		t.Fatalf("listing had the device check the person %d times", n)
	}

	show := func(id, want string, checks int, after string) map[string]any {
		t.Helper()
		r.shell(`{"t":"sitePasswordShow","tab":` + key + `,"login":"` + id + `"}`)
		m := r.waitFor(func(m map[string]any) bool { return m["t"] == "sitePasswordShown" })
		if m["id"] != id || m["password"] != want || m["error"] != nil || len(r.sys.Checks()) != checks {
			t.Fatalf("shown %s: %v, %d checks, want %d", after, m, len(r.sys.Checks()), checks)
		}
		return m
	}
	if m := show(id, "correct horse", 1, "first"); m["heldUntil"] == nil || m["heldUntil"] == float64(0) {
		t.Fatalf("the panel isn't told until when the check holds: %v", m)
	}
	if checks := r.sys.Checks(); checks[0].Subtitle != "shop.example.com" {
		t.Fatalf("the device's check: %+v", checks)
	}
	show(second, "another", 1, "another while the check holds")
	r.shell(`{"t":"sitePasswordCopy","tab":` + key + `,"login":"` + id + `"}`)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "sitePasswordCopied" })
	if m["id"] != id || m["password"] != nil || m["error"] != nil || r.sys.Secret() != "correct horse" || r.e.Clipboard() == "correct horse" || len(r.sys.Checks()) != 1 {
		t.Fatalf("copied: %v, as a secret %q, plainly %q, %d checks", m, r.sys.Secret(), r.e.Clipboard(), len(r.sys.Checks()))
	}
	// The panel closed, or its list asked for anew, ends the hold.
	r.shell(`{"t":"sitePasswordsClosed"}`)
	show(id, "correct horse", 2, "after the panel closed")
	show(id, "correct horse", 2, "again at once")
	r.shell(`{"t":"sitePasswordsList","tab":` + key + `}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "sitePasswordsList" })
	show(id, "correct horse", 3, "after the panel opened anew")

	// A login of another site is refused, though the check holds, as is a login asked for
	// through a tab of another window.
	all, _ := r.a.Passwords.List()
	var elsewhere string
	for _, l := range all {
		if l.Origin == "https://mail.example.org" {
			elsewhere = l.ID
		}
	}
	for _, what := range []string{"sitePasswordShow", "sitePasswordCopy"} {
		r.shell(`{"t":"` + what + `","tab":` + key + `,"login":"` + elsewhere + `"}`)
		m := r.waitFor(func(m map[string]any) bool { return m["t"] == "sitePasswordShown" || m["t"] == "sitePasswordCopied" })
		if m["error"] != "gone" || m["password"] != nil || r.sys.Secret() == "elsewhere" {
			t.Fatalf("%s of another site's login: %v, the clipboard's secret %q", what, m, r.sys.Secret())
		}
	}
	other := r.openSecondWindow()
	snapshot := r.waitOn(other, func(m map[string]any) bool { return m["t"] == "snapshot" })
	if snapshot["sitePasswords"].(map[string]any)[key] != float64(3) {
		t.Fatalf("the snapshot's counts: %v", snapshot["sitePasswords"])
	}
	r.e.Post(func() {
		r.a.ShellMessage(2, []byte(`{"t":"sitePasswordShow","tab":`+key+`,"login":"`+id+`"}`))
	})
	if m := r.waitOn(other, func(m map[string]any) bool { return m["t"] == "sitePasswordShown" }); m["error"] != "gone" || m["password"] != nil {
		t.Fatalf("shown through another window's tab: %v", m)
	}
	if n := len(r.sys.Checks()); n != 3 {
		t.Fatalf("refusals had the device check the person: %d checks", n)
	}

	// A deleted login is counted out.
	r.a.Passwords.Delete(second)
	counted(2)
}

// Edit in the key's panel: sitePasswordEdit has the device check the person, as Show does,
// and answers with the login's username and password; sitePasswordSave changes both while
// that check holds, tells the logins' listeners, and sends the list again with the check
// still holding. A save with no check held, for another site's login, from another window,
// with no password, or onto another login's username, is refused and changes nothing.
func TestEditingASavedPasswordFromTheKeysPanel(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	heard := make(chan struct{}, 16)
	r.a.Passwords.OnChanged(func() { heard <- struct{}{} })
	r.a.Passwords.Import([]browserdata.Login{
		{Origin: "https://shop.example.com", Username: "asha@example.org", Password: "correct horse"},
		{Origin: "https://shop.example.com", Username: "asha.work", Password: "tulip-Harbor-42-violet"},
		{Origin: "https://mail.example.org", Username: "asha@example.org", Password: "elsewhere"},
	})
	<-heard
	r.visit("https://shop.example.com/account")
	key := fmt.Sprint(r.activeTab())
	ids := map[string]string{}
	all, _ := r.a.Passwords.List()
	for _, l := range all {
		ids[l.Origin+" "+l.Username] = l.ID
	}
	id, elsewhere := ids["https://shop.example.com asha@example.org"], ids["https://mail.example.org asha@example.org"]
	logins := func() string {
		t.Helper()
		out := ""
		list, _ := r.a.Passwords.List()
		for _, l := range list {
			p, _ := r.a.Passwords.Password(passwords.Checked(context.Background()), l.ID)
			out += l.Origin + " " + l.Username + " " + p + "|"
		}
		return out
	}
	save := func(window engine.WindowID, got <-chan []byte, login, username, password, want string) {
		t.Helper()
		r.e.Post(func() {
			r.a.ShellMessage(window, []byte(`{"t":"sitePasswordSave","tab":`+key+`,"login":"`+login+`","username":`+toJSON(username)+`,"password":`+toJSON(password)+`}`))
		})
		if m := r.waitOn(got, func(m map[string]any) bool { return m["t"] == "sitePasswordSaved" }); m["id"] != login || want == "" && m["error"] != nil || want != "" && m["error"] != want {
			t.Fatalf("saving %s as %q %q: %v, want %q", login, username, password, m, want)
		}
	}
	r.shell(`{"t":"sitePasswordsList","tab":` + key + `}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "sitePasswordsList" })
	before := logins()
	save(1, r.got, id, "asha", "new one", "denied")
	if logins() != before || len(r.sys.Checks()) != 0 {
		t.Fatalf("a save with no check held: %s, %d checks", logins(), len(r.sys.Checks()))
	}

	r.shell(`{"t":"sitePasswordEdit","tab":` + key + `,"login":"` + id + `"}`)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "sitePasswordEditing" })
	if m["id"] != id || m["username"] != "asha@example.org" || m["password"] != "correct horse" || m["error"] != nil || m["heldUntil"] == float64(0) || len(r.sys.Checks()) != 1 {
		t.Fatalf("editing: %v, %d checks", m, len(r.sys.Checks()))
	}
	// Refused, each changing nothing.
	save(1, r.got, id, "asha", "", "empty")
	save(1, r.got, id, "asha.work", "new one", "taken")
	save(1, r.got, elsewhere, "asha", "new one", "gone")
	other := r.openSecondWindow()
	r.waitOn(other, func(m map[string]any) bool { return m["t"] == "snapshot" })
	save(2, other, id, "asha", "new one", "gone")
	if logins() != before {
		t.Fatalf("refused saves changed %q to %q", before, logins())
	}

	save(1, r.got, id, "asha.renamed", "a new one", "")
	select {
	case <-heard:
	case <-time.After(5 * time.Second):
		t.Fatal("the logins' listeners weren't told of the edit")
	}
	list := r.waitFor(func(m map[string]any) bool { return m["t"] == "sitePasswordsList" })["sitePasswordsList"].(map[string]any)
	if !strings.Contains(toJSON(list["logins"]), `"username":"asha.renamed"`) || strings.Contains(toJSON(list), "a new one") {
		t.Fatalf("the list after a save: %v", list)
	}
	if got := logins(); !strings.Contains(got, "https://shop.example.com asha.renamed a new one|") || strings.Contains(got, "correct horse") {
		t.Fatalf("after the save: %s", got)
	}
	// The list sent again ends no hold: another Edit asks no second check.
	r.shell(`{"t":"sitePasswordEdit","tab":` + key + `,"login":"` + id + `"}`)
	if m := r.waitFor(func(m map[string]any) bool { return m["t"] == "sitePasswordEditing" }); m["password"] != "a new one" || len(r.sys.Checks()) != 1 {
		t.Fatalf("editing again: %v, %d checks", m, len(r.sys.Checks()))
	}
	// The panel closed, its check holds no more.
	r.shell(`{"t":"sitePasswordsClosed"}`)
	save(1, r.got, id, "asha", "third", "denied")
}
