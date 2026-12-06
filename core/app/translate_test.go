package app_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"projectb/app"
	"projectb/engine"
	"projectb/profiles"
	"projectb/translate"
	"projectb/translate/page"
)

// A Japanese page is offered; Translate tells each frame of the tab to translate, the
// blocks a frame sends come back translated into English, the page's language noted, and a
// frame that loads later is told too; Show original tells them all; a page in English is
// offered nothing, and Never translate Japanese stops the offer.
func TestAPageIsOfferedAndTranslated(t *testing.T) {
	dir := t.TempDir()
	translate.Pretend(filepath.Join(dir, "translate"), []string{"ja"}, nil)
	r := start(t, dir)
	defer r.stop()
	if r.e.PageScript(engine.PageTranslate) != page.Script || page.Script == "" {
		t.Fatal("the engine wasn't given the translate script")
	}
	r.visit("https://news.example/")
	tab := r.activeTab()
	top := engine.FormFrame{Tab: tab, Frame: "top", Document: "d1", Origin: "https://news.example", Top: true}
	ad := engine.FormFrame{Tab: tab, Frame: "ad", Document: "d2", Origin: "https://ads.example"}
	tell := func(from engine.FormFrame, kind, payload string) {
		r.e.Post(func() { r.e.PageScriptMessage(engine.PageTranslate, from, kind, payload) })
	}
	state := func(want string) map[string]any {
		t.Helper()
		got := r.waitForTab(func(tb map[string]any) bool {
			tr, _ := tb["translate"].(map[string]any)
			return tr != nil && tr["state"] == want
		})
		return got["translate"].(map[string]any)
	}
	sent := func(kind string, to engine.FormFrame) string {
		t.Helper()
		var payload string
		waitUntil(t, kind+" sent to "+to.Frame, func() bool {
			for _, s := range r.e.PagesSent() {
				if s.World == engine.PageTranslate && s.Kind == kind && s.To.Frame == to.Frame {
					payload = s.Payload
					return true
				}
			}
			return false
		})
		return payload
	}

	tell(top, "ready", `{"top":true,"lang":"ja","sample":"今日は"}`)
	if tr := state("offered"); tr["from"] != "ja" || tr["into"] != "en" {
		t.Fatalf("offered %v", tr)
	}
	r.shell(`{"t":"translatePage","tab":` + jsonOf(tab) + `}`)
	state("translating")
	sent("translate", top)
	tell(top, "blocks", `{"id":1,"html":true,"blocks":["今日は <a i=\"0\">世界</a>"]}`)
	var got struct {
		ID     int
		Blocks []string
	}
	json.Unmarshal([]byte(sent("translated", top)), &got)
	if got.ID != 1 || len(got.Blocks) != 1 || got.Blocks[0] != `[en] 今日は <a i="0">[en] 世界</a>` {
		t.Fatalf("translated %+v", got)
	}
	tell(top, "done", `{}`)
	state("translated")
	tell(ad, "ready", `{"top":false,"lang":"","sample":""}`)
	sent("translate", ad)

	r.shell(`{"t":"translateOriginal","tab":` + jsonOf(tab) + `}`)
	state("offered")
	sent("original", ad)

	r.shell(`{"t":"translateNeverLanguage","tab":` + jsonOf(tab) + `}`)
	state("quiet")
	waitUntil(t, "Japanese never translated", func() bool {
		var never []string
		r.onMain(func() { never = r.a.Prefs.All().TranslateNever })
		return strings.Join(never, ",") == "ja"
	})

	r.visit("https://english.example/")
	en := engine.FormFrame{Tab: tab, Frame: "top", Document: "d3", Origin: "https://english.example", Top: true}
	tell(en, "ready", `{"top":true,"lang":"en","sample":"Hello"}`)
	r.waitForTab(func(tb map[string]any) bool { return tb["url"] == "https://english.example/" && tb["translate"] == nil })
}

// A first start has no catalogue: once it is fetched, the shells hear its languages, for
// Translate…'s choosers, and so does Settings.
func TestTheShellsHearTheLanguagesOnceTheCatalogueComes(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	cat, _ := json.Marshal(translate.Catalog{Format: 1, Directions: map[string]translate.Direction{
		"ja-en": {From: "ja", To: "en"}, "en-ja": {From: "en", To: "ja"},
	}})
	files := map[string][]byte{"/catalog.json": cat, "/catalog.json.sig": []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, cat)))}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if b, ok := files[req.URL.Path]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, req)
	}))
	defer srv.Close()
	dir := t.TempDir()
	r := startWith(t, app.Config{ProfileDir: dir, Profiles: profiles.New(t.TempDir()),
		Translate: translate.Setup{BaseURL: srv.URL + "/", Key: pub}})
	defer r.stop()
	r.waitFor(func(m map[string]any) bool {
		ls, _ := m["translateLanguages"].([]any)
		return m["t"] == "translateLanguages" && slices.Contains(ls, any("ja"))
	})
}

func jsonOf(v any) string { b, _ := json.Marshal(v); return string(b) }
