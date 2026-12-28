package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"projectb/commands"
	"projectb/engine"
)

// rightClick fires a right-click on what spec says, as JSON, and returns the menu sent.
func (r *rig) rightClick(spec string) map[string]any {
	r.t.Helper()
	r.e.Fire(1, 0, "contextMenu", spec)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "contextMenu" && m["contextMenu"] != nil })
	return m["contextMenu"].(map[string]any)
}

// ids are a menu's action ids, a submenu's after its own.
func ids(menu map[string]any) []string {
	var out []string
	var walk func([]any)
	walk = func(list []any) {
		for _, a := range list {
			a := a.(map[string]any)
			out = append(out, a["id"].(string))
			if sub, ok := a["actions"].([]any); ok {
				walk(sub)
			}
		}
	}
	walk(menu["actions"].([]any))
	return out
}

func (r *rig) choose(menu map[string]any, item string) {
	r.shell(fmt.Sprintf(`{"t":"contextMenuChoose","id":%v,"item":%q}`, menu["id"], item))
	r.waitFor(func(m map[string]any) bool { return m["t"] == "contextMenu" && m["contextMenu"] == nil })
}

func TestARightClickSendsWhatCanRunThere(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	// Off the Mac, which adds Inspect to each (TestInspectInThePagesMenu).
	r.onMain(func() { r.a.Commands.WriteFor(commands.Linux) })
	r.visit("https://a.test/")
	r.show(1)

	link := r.rightClick(`{"link":"https://b.test/","linkText":"b"}`)
	if got := ids(link); !slices.Equal(got, []string{"link.newTab", "link.newWindow", "link.copy", "link.saveAs"}) {
		t.Fatalf("link menu = %v", got)
	}
	if link["link"] != "https://b.test/" || link["tab"] != float64(1) {
		t.Fatalf("the context should come too: %v", link)
	}
	if got := ids(r.rightClick(`{"link":"mailto:a@b.test"}`)); !slices.Equal(got, []string{"link.copy"}) {
		t.Fatalf("a mail link opens no tab: %v", got)
	}
	if got := ids(r.rightClick(`{"src":"https://a.test/i.png","media":"image"}`)); !slices.Equal(got, []string{"image.newTab", "image.saveAs", "image.copyAddress"}) {
		t.Fatalf("image menu = %v", got)
	}
	sel := r.rightClick(`{"selection":"set up your workspace and open the dashboard"}`)
	if got := ids(sel); !slices.Equal(got, []string{"selection.copy", "selection.search"}) {
		t.Fatalf("selection menu = %v", got)
	}
	if title := sel["actions"].([]any)[1].(map[string]any)["title"]; title != "Search for “set up your workspace an…”" {
		t.Fatalf("search title = %q", title)
	}
	field := r.rightClick(`{"editable":true}`)
	if got := ids(field); !slices.Equal(got, []string{"edit.undo", "edit.redo", "edit.cut", "edit.copy", "edit.paste", "edit.selectAll"}) {
		t.Fatalf("field menu = %v", got)
	}
	if cut := field["actions"].([]any)[2].(map[string]any); cut["enabled"] != false {
		t.Fatalf("cut needs a selection: %v", cut)
	}
	page := r.rightClick(`{}`)
	if got := ids(page); !slices.Equal(got, []string{"page.back", "page.forward", "page.reload", "page.print"}) {
		t.Fatalf("page menu = %v", got)
	}
	if back := page["actions"].([]any)[0].(map[string]any); back["enabled"] != false {
		t.Fatalf("nowhere to go back to: %v", back)
	}
}

func TestAChosenActionRuns(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.choose(r.rightClick(`{"link":"https://b.test/"}`), "link.copy")
	r.e.Settle()
	if got := r.e.Clipboard(); got != "https://b.test/" {
		t.Fatalf("clipboard = %q", got)
	}

	// A new tab opens behind, in the same window.
	r.choose(r.rightClick(`{"link":"https://b.test/"}`), "link.newTab")
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })
	if m["active"] != float64(1) {
		t.Fatalf("the link's tab should open behind: %v", m)
	}
	r.waitForTab(func(tab map[string]any) bool {
		return tab["url"] == "https://b.test/" && tab["loading"] == false && tab["title"] != ""
	})

	r.choose(r.rightClick(`{"selection":"two words"}`), "selection.copy")
	r.e.Settle()
	if got := r.e.Clipboard(); got != "two words" {
		t.Fatalf("clipboard = %q", got)
	}

	// An editing action gives the page the keyboard first.
	r.choose(r.rightClick(`{"editable":true}`), "edit.paste")
	r.e.Settle()
	if got := r.e.Edits(); !slices.Equal(got, []engine.EditCommand{engine.EditPaste}) {
		t.Fatalf("edits = %v", got)
	}
}

func TestAMenuGoesWithoutRunningAnything(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	// Closed: a late choice does nothing.
	menu := r.rightClick(`{"link":"https://b.test/"}`)
	r.shell(fmt.Sprintf(`{"t":"contextMenuClose","id":%v}`, menu["id"]))
	r.waitFor(func(m map[string]any) bool { return m["t"] == "contextMenu" && m["contextMenu"] == nil })
	r.shell(fmt.Sprintf(`{"t":"contextMenuChoose","id":%v,"item":"link.copy"}`, menu["id"]))

	// Replaced: the older menu's choice does nothing.
	older := r.rightClick(`{"link":"https://c.test/"}`)
	r.rightClick(`{"link":"https://d.test/"}`)
	r.shell(fmt.Sprintf(`{"t":"contextMenuChoose","id":%v,"item":"link.copy"}`, older["id"]))

	// An action the menu didn't offer does nothing.
	r.shell(fmt.Sprintf(`{"t":"contextMenuChoose","id":%v,"item":"page.reload"}`, r.rightClick(`{"link":"https://e.test/"}`)["id"]))

	// The page navigating drops the menu.
	r.rightClick(`{"link":"https://f.test/"}`)
	r.shell(`{"t":"navigate","text":"https://g.test/"}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "contextMenu" && m["contextMenu"] == nil })
	r.waitForTab(func(tab map[string]any) bool {
		return tab["url"] == "https://g.test/" && tab["loading"] == false && tab["title"] != ""
	})

	r.e.Settle()
	if got := r.e.Clipboard(); got != "" {
		t.Fatalf("nothing should have been copied: %q", got)
	}
}

// A phone's sheet has no Save panel: it downloads at once and shares, copies a link's words
// and the image itself, and shows the image pressed once the engine has fetched it.
func TestAPhoneMenuDownloadsSharesAndCopies(t *testing.T) {
	r := startOn(t, "mwshell")
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	link := r.rightClick(`{"link":"https://b.test/f.zip","linkText":" The file "}`)
	if got := ids(link); !slices.Equal(got, []string{"link.newTab", "link.newWindow", "link.copy", "link.copyText", "link.download", "link.share"}) {
		t.Fatalf("phone link menu = %v", got)
	}
	if got := ids(r.rightClick(`{"link":"mailto:a@b.test"}`)); !slices.Equal(got, []string{"link.copy", "link.share"}) {
		t.Fatalf("a mail link has no words to copy and no download: %v", got)
	}

	// A linked image has both sets, and its picture follows.
	both := r.rightClick(`{"link":"https://b.test/","src":"https://a.test/i.png","media":"image"}`)
	if got := ids(both); !slices.Equal(got, []string{"link.newTab", "link.newWindow", "link.copy", "link.download", "link.share",
		"image.newTab", "image.download", "image.copy", "image.share", "image.copyAddress"}) {
		t.Fatalf("linked image menu = %v", got)
	}
	thumb := r.waitFor(func(m map[string]any) bool {
		c, _ := m["contextMenu"].(map[string]any)
		return m["t"] == "contextMenu" && c != nil && c["id"] == both["id"] && c["thumb"] != nil
	})["contextMenu"].(map[string]any)
	if !strings.HasPrefix(thumb["thumb"].(string), "data:image/png;base64,") {
		t.Fatalf("thumb = %.40v", thumb["thumb"])
	}
	if saved := r.e.SavedImages(); len(saved) != 1 || saved[0].URL != "https://a.test/i.png" || saved[0].MaxSize != 120 {
		t.Fatalf("the picture is asked for once, small: %v", saved)
	}

	r.choose(r.rightClick(`{"link":"https://b.test/f.zip","linkText":" The file "}`), "link.copyText")
	r.e.Settle()
	if got := r.e.Clipboard(); got != "The file" {
		t.Fatalf("clipboard = %q", got)
	}
	r.choose(r.rightClick(`{"link":"https://b.test/f.zip"}`), "link.share")
	r.e.Settle()
	if got := r.e.SharedText(); got != "https://b.test/f.zip" {
		t.Fatalf("shared = %q", got)
	}
	r.choose(r.rightClick(`{"link":"https://b.test/f.zip"}`), "link.download")
	r.waitFor(func(m map[string]any) bool {
		list, _ := m["downloads"].([]any)
		return m["t"] == "downloads" && len(list) == 1 && list[0].(map[string]any)["url"] == "https://b.test/f.zip"
	})

	image := `{"src":"https://a.test/i.png","media":"image"}`
	r.choose(r.rightClick(image), "image.copy")
	r.e.Settle()
	r.e.Settle()
	copied := r.e.CopiedImage()
	if filepath.Base(filepath.Dir(copied)) != "shared" {
		t.Fatalf("copied = %q", copied)
	}
	if _, err := os.Stat(copied); err != nil {
		t.Fatalf("the image to copy should be there: %v", err)
	}
	r.choose(r.rightClick(image), "image.share")
	r.e.Settle()
	r.e.Settle()
	if shared := r.e.Shared(); filepath.Base(filepath.Dir(shared)) != "shared" || shared == copied {
		t.Fatalf("shared = %q", shared)
	}
	if saved := r.e.SavedImages(); saved[len(saved)-1].MaxSize != 0 {
		t.Fatalf("a shared image keeps its size: %v", saved)
	}
}

// Copy Address copies the page in front's, says so, and leaves our own pages' alone.
func TestCopyAddressCopiesTheAddressOfThePageInFront(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/week?of=52#mon")
	r.shell(`{"t":"run","text":"tab.copyAddress"}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "toast" && m["text"] == "Address copied" })
	if got := r.e.Clipboard(); got != "https://a.test/week?of=52#mon" {
		t.Fatalf("clipboard = %q", got)
	}
	r.openPage("history.show", "history")
	r.onMain(func() { r.e.WriteClipboard("before") })
	r.shell(`{"t":"run","text":"tab.copyAddress"}`)
	r.e.Settle()
	if got := r.e.Clipboard(); got != "before" {
		t.Fatalf("on History the clipboard = %q", got)
	}
}

// A press on a misspelt word offers the system's words for it above the usual rows, and one
// chosen takes its place; on a word spelt right the menu is the usual one.
func TestAMisspeltWordOffersTheSystemsWords(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	usual := ids(r.rightClick(`{"editable":true,"selection":"words"}`))
	if slices.ContainsFunc(usual, func(id string) bool { return strings.HasPrefix(id, "spelling.") }) {
		t.Fatalf("a word spelt right offers %v", usual)
	}
	menu := r.rightClick(`{"editable":true,"selection":"wrods","misspelt":"wrods","suggestions":["words","rods"]}`)
	if got := ids(menu); !slices.Equal(got, append([]string{"spelling.0", "spelling.1"}, usual...)) {
		t.Fatalf("menu = %v", got)
	}
	r.choose(menu, "spelling.1")
	if got := r.e.Respelt(); got != "rods" {
		t.Fatalf("the page got %q", got)
	}
	none := r.rightClick(`{"editable":true,"selection":"qqxz","misspelt":"qqxz"}`)
	if got := ids(none); !slices.Equal(got, append([]string{"spelling.none"}, usual...)) {
		t.Fatalf("with no words for it, menu = %v", got)
	}
}
