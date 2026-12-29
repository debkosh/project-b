package app

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/net/idna"

	"projectb/documents"
	"projectb/downloads"
	"projectb/engine"
	"projectb/sites"
	"projectb/tabs"
	"projectb/timeline"
	"projectb/tones"
)

// startDocuments makes the documents' manager, once the tabs, the prefs and the window are there.
func (a *App) startDocuments(e engine.Engine) {
	a.Documents = documents.New(e)
	a.Documents.OnLink, a.Documents.Look = a.askLink, a.documentLook
	a.Documents.OnAct = func(tab engine.TabID, id string) {
		switch id {
		case "save":
			a.saveDocument(tab)
		case "print":
			a.print(e, tab)
		case "open":
			a.openDocumentOutside(tab)
		}
	}
	a.Documents.OnFound = func(tab engine.TabID, request, matches, active int) { a.finds.reply(tab, request, matches, active) }
	a.Tabs.AskDocument(a.askDocument)
	a.Prefs.OnThemeChanged(func(string) { a.Documents.LookChanged() })
	a.Window.OnColorChanged(func(string) { a.Documents.LookChanged() })
	a.Tabs.OnClosed(func(t tabs.Tab) {
		a.dialogs.unask(t.ID)
		a.Documents.Closed(t.ID)
	})
	a.Tabs.OnDocument(func(tab engine.TabID) {
		a.dialogs.unask(tab)
		a.Documents.Loading(tab)
		if a.finds.byTab[tab] != nil {
			a.finds.closeTab(tab)
		}
	})
	a.Tabs.OnDocumentCopy(func(t tabs.Tab) {
		if a.openDocument(documentPath(t), t.Title) {
			a.Tabs.Rename(a.Tabs.ActiveID(), t.Name)
		}
	})
}

// askDocument asks the person before a document's tab closes, or loads its page afresh, while something
// filled in there isn't saved, and says whether it does; do runs at yes.
func (a *App) askDocument(tab engine.TabID, reload bool, do func()) bool {
	if !a.unsavedDocument(tab) {
		return false
	}
	d := pageDialog{Tab: tab, Kind: "beforeunload", Title: "Close this file?", Message: "What you filled in isn't saved. To keep it, stay and save a copy.", OK: "Close", Cancel: "Stay"}
	if reload {
		d.Title, d.OK = "Reload this file?", "Reload"
	}
	// Asked about a link still, the person has moved on from it.
	a.dialogs.unask(tab)
	a.dialogs.ask(d, func(yes bool) {
		if yes {
			do()
		}
	})
	a.dialogs.showLeaving(a.Tabs.WindowOf(tab))
	return true
}

// unsavedDocument says whether closing a document's tab would lose what was filled in: a page that
// crashed has lost it already.
func (a *App) unsavedDocument(tab engine.TabID) bool {
	t, _ := a.Tabs.Get(tab)
	return !t.Crashed && a.Documents.Edited(tab)
}

// openDocumentOutside opens a document's file, as it was opened, in the system's app for it.
func (a *App) openDocumentOutside(tab engine.TabID) {
	if t, _ := a.Tabs.Get(tab); t.Document {
		a.System.OpenFile(documentPath(t))
	}
}

// documentPath is where a document's file is: a path, or a phone's content:// address.
func documentPath(t tabs.Tab) string {
	if u, err := url.Parse(t.URL); err == nil && u.Scheme == "file" {
		return u.Path
	}
	return t.URL
}

// saveDocument keeps a document as a new file in the Downloads folder, with what was filled in: "tides.pdf"
// then as "tides - filled in.pdf". The file it was opened from stays as it is.
func (a *App) saveDocument(tab engine.TabID) {
	t, _ := a.Tabs.Get(tab)
	name, ext := t.Title, filepath.Ext(t.Title)
	a.Documents.Save(tab, func(file []byte) {
		// The viewer opens only PDFs here, and what it gives back goes by a PDF's name.
		if !bytes.HasPrefix(file, []byte("%PDF-")) {
			timeline.Warnf("documents: tab %d gave no PDF to save", tab)
			a.saveFailed(tab, nil)
			return
		}
		if a.Documents.Filled(tab) {
			name = strings.TrimSuffix(name, ext) + " - filled in" + ext
		}
		id, err := a.Downloads.KeepAs(name, bytes.NewReader(file), "Copy")
		if err != nil {
			timeline.Errorf("documents: %v", err)
			a.saveFailed(tab, err)
			return
		}
		a.Documents.Kept(tab)
		a.Shell.SendTo(a.Tabs.WindowOf(tab), map[string]any{"t": "downloadStarted", "id": id})
	})
}

// saveFailed tells the person a copy wasn't saved, and stays until they have read it: on a phone the app
// can be swiped away with what they filled in, and no question asked.
func (a *App) saveFailed(tab engine.TabID, err error) {
	why := "The file couldn't be written to Downloads."
	if errors.Is(err, syscall.ENOSPC) {
		why = "There's no space left."
	}
	// A question the tab has up gets a no, so the file stays, and this takes its place.
	a.dialogs.unask(tab)
	a.dialogs.ask(pageDialog{Tab: tab, Kind: "alert", Title: "Couldn't save a copy", Message: why, OK: "OK"}, func(bool) {})
}

// viewerColours are the viewer's names for our tones (core/tones). Its other colours, a found word's and a code
// file's, are its own.
var viewerColours = map[string]string{
	"text": "--text", "muted": "--muted", "surface": "--surface", "line": "--line", "danger": "--danger",
	"strip": "--bar", "round": "--frame", "chosen": "--accent-soft", "hover": "--hover",
	"accent": "--accent", "fill": "--accent-fill", "on-accent": "--on-accent",
}

// documentLook is the theme, and both sets of our colours for the viewer to pick from, as for a page of ours.
func (a *App) documentLook() map[string]any {
	set := func(dark bool) map[string]string {
		p, out := tones.For(a.Window.Color(), dark), map[string]string{}
		for theirs, ours := range viewerColours {
			out[theirs] = p[ours]
		}
		return out
	}
	return map[string]any{"theme": a.Prefs.Theme(), "colours": map[string]any{"light": set(false), "dark": set(true)}}
}

// longestShown is how much of a link's address its question shows: with how much more there is, it
// fits the 12 lines the phone's own layout gives a question.
const longestShown = 300

// askLink asks the person about a link pressed in a document. The address is the file's words, which
// can carry the rest of it out, so the question shows it whole, or says how much more there is,
// its host first and apart. Yes opens that same address in a web tab beside the document, a mail address
// in the mail app.
func (a *App) askLink(tab engine.TabID, u *url.URL) {
	link, host, ok := plainLink(u)
	if !ok {
		return
	}
	shown := link
	if len(shown) > longestShown {
		shown = fmt.Sprintf("%s… and %d more characters", link[:longestShown], len(link)-longestShown)
	}
	if host != "" {
		host = sites.Name(host)
		shown = host + "\n\n" + shown
	}
	d := pageDialog{Tab: tab, Kind: "confirm", Title: "Open this link?", Message: shown, Host: host, OK: "Open", Cancel: "Cancel"}
	a.dialogs.ask(d, func(yes bool) {
		switch {
		case !yes:
		case host == "":
			a.openOutsideOr(link, func(string) {}, func() {})
		default:
			a.Tabs.OpenBeside(tab, link)
		}
	})
}

// plainLink is a link's address as it is shown and opened: a name and password in it left out, as
// they pass for a host, and nothing but ASCII, so no letter looks like another or turns the
// line's direction. host is the web address's; a mail address has none.
func plainLink(u *url.URL) (link, host string, ok bool) {
	plain := *u
	plain.User = nil
	if u.Scheme != "mailto" {
		name, err := idna.Lookup.ToASCII(u.Hostname())
		if err != nil && net.ParseIP(u.Hostname()) == nil || u.Hostname() == "" {
			return "", "", false
		}
		if err == nil {
			plain.Host = name
			if port := u.Port(); port != "" {
				plain.Host += ":" + port
			}
		}
		host = plain.Host
	}
	var b strings.Builder
	for _, c := range []byte(plain.String()) {
		if c < 0x80 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String(), host, true
}

// openDocument shows the file at path, or at a phone's content:// address, in a tab of its own,
// beside the active one, in the sealed viewer (docs/documents.md). false when it can't, so the OS opens it.
func (a *App) openDocument(path, name string) bool {
	if a.noWindow() {
		return false
	}
	f, err := a.System.ReadFile(path)
	if err != nil {
		timeline.Warnf("documents: %v", err)
		return false
	}
	tab, err := a.Documents.Open(f, name)
	if err != nil {
		timeline.Warnf("documents: %v", err)
		return false
	}
	a.Window.Request(a.Tabs.Front(), engine.WindowFront)
	a.Tabs.OpenDocument(tab, downloads.AddressOf(path), name)
	return true
}
