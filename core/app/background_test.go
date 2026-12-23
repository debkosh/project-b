package app_test

import (
	"fmt"
	"strings"
	"testing"
)

const scene = `{"scene":"ranges","looks":{"ranges":{"colours":["#ff0000"]}}}`

func (r *rig) picture(id float64) string {
	r.t.Helper()
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "background" && m["id"] == id })
	src, _ := m["src"].(string)
	return src
}

// A shell asks for the picture behind its new tab: none until a scene is chosen, then the
// person's, or the one it tries before it is kept.
func TestTheShellAsksForTheBackground(t *testing.T) {
	r := start(t, t.TempDir())
	r.shell(`{"t":"background","id":1,"w":120,"h":80}`)
	if src := r.picture(1); src != "" {
		t.Fatalf("the plain page has a picture: %.40s", src)
	}
	r.shell(`{"t":"background","id":2,"w":120,"h":80,"show":"sun","choice":` + scene + `}`)
	tried := r.picture(2)
	if !strings.HasPrefix(tried, "data:image/jpeg;base64,") {
		t.Fatalf("trying a scene gives %.40q", tried)
	}
	r.shell(`{"t":"setPref","name":"background","value":"` + strings.ReplaceAll(scene, `"`, `\"`) + `"}`)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "prefs" })
	kept := m["prefs"].(map[string]any)["background"].(map[string]any)
	if kept["scene"] != "ranges" {
		t.Fatalf("kept %v", kept)
	}
	r.shell(`{"t":"background","id":3,"w":120,"h":80,"show":"sun"}`)
	if r.picture(3) != tried {
		t.Fatal("the kept scene isn't the one tried")
	}
	r.shell(`{"t":"backgroundChoices","id":4,"w":112,"h":84}`)
	m = r.waitFor(func(m map[string]any) bool { return m["t"] == "backgroundChoices" })
	if len(m["scenes"].([]any)) != 17 || len(m["sets"].([]any)) != 6 {
		t.Fatalf("%d scenes and %d sets", len(m["scenes"].([]any)), len(m["sets"].([]any)))
	}
}

// Settings' Background opens a new tab in its window, whose shell is asked for the panel.
func TestSettingsBackgroundOpensThePanelOnANewTab(t *testing.T) {
	r := start(t, t.TempDir())
	r.openSettings()
	tabs := func() (n int) {
		done := make(chan struct{})
		r.e.Post(func() { n = len(r.a.Tabs.AllIn(1)); close(done) })
		<-done
		return n
	}
	before := tabs()
	r.settings(`{"t":"chooseBackground"}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "chooseBackground" })
	if now := tabs(); now != before+1 {
		t.Fatalf("%d tabs, %d before", now, before)
	}
}

// A shell asks what moves over the picture: nothing while Movement is off, and with it on, the
// pieces and how long they play.
func TestBackgroundMoves(t *testing.T) {
	r := start(t, t.TempDir())
	ask := func(id int, choice string) map[string]any {
		r.shell(fmt.Sprintf(`{"t":"backgroundMoves","id":%d,"w":400,"h":300,"from":0,"choice":%s}`, id, choice))
		return r.waitFor(func(m map[string]any) bool { return m["t"] == "backgroundMoves" && m["id"] == float64(id) })
	}
	if m := ask(1, `{"scene":"clouds"}`); len(m["moves"].([]any)) != 0 {
		t.Errorf("off, %d pieces", len(m["moves"].([]any)))
	}
	m := ask(2, `{"scene":"clouds","moving":true}`)
	if len(m["moves"].([]any)) != 2 || m["seconds"] != 12.0 {
		t.Errorf("on: %d pieces for %v seconds", len(m["moves"].([]any)), m["seconds"])
	}
	r.sys.SetSavingPower(true)
	if m := ask(3, `{"scene":"clouds","moving":true}`); len(m["moves"].([]any)) != 0 {
		t.Errorf("saving the battery, %d pieces", len(m["moves"].([]any)))
	}
}
