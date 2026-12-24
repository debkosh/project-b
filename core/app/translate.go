package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"projectb/engine"
	"projectb/prefs"
	"projectb/settings"
	"projectb/shell"
	"projectb/sites"
	"projectb/tabs"
	"projectb/timeline"
	"projectb/translate"
	"projectb/translate/page"
)

// Translating pages (docs/translate.md): the translate script runs in every frame of a web
// page and tells Go when its page has settled, the tab's own frame with a sample of its text;
// Go detects the language and offers, or translates at once for a language always translated.
// On Translate it downloads the languages it needs, then tells each frame to translate, and
// translates the blocks each sends, off the main thread, with the models it keeps loaded.

// translator is the app's side of it, on the main thread, but for the translations and
// downloads it runs, which post their answers back.
type translator struct {
	a *App
	e engine.Engine
	m *translate.Manager
	// system is the system's language, as core/translate names it.
	system string
	// languages are the tabs' pages', as detected, whatever is offered (tabs.detectLanguage).
	languages map[engine.TabID]string
	// frames are each tab's frames whose script is ready, for their document.
	frames map[engine.TabID][]engine.FormFrame
	// downloading is the tabs waiting on each language's download.
	downloading map[string][]engine.TabID
	cancel      map[string]context.CancelFunc
}

// translateDir is the models' folder, shared as the lists' is.
func translateDir(cfg Config) string {
	if cfg.Profile != "" && cfg.Profiles != nil {
		return filepath.Join(cfg.Profiles.Root(), "translate")
	}
	return filepath.Join(cfg.ProfileDir, "translate")
}

func (a *App) startTranslate(e engine.Engine, cfg Config) {
	s := cfg.Translate
	if s.Dir == "" {
		s.Dir = translateDir(cfg)
	}
	if s.Platform == "" && runtime.GOOS == "android" {
		s.Platform = "android"
	}
	t := &translator{a: a, e: e, m: translate.New(s), languages: map[engine.TabID]string{}, frames: map[engine.TabID][]engine.FormFrame{},
		downloading: map[string][]engine.TabID{}, cancel: map[string]context.CancelFunc{}}
	for _, l := range cfg.Languages {
		if c := translate.Canonical(l); c != "" {
			t.system = c
			break
		}
	}
	if t.system == "" {
		t.system = translate.Pivot
	}
	a.Translate, a.translator = t.m, t
	e.SetPageScript(engine.PageTranslate, page.Script)
	a.Tabs.OnClosed(func(tab tabs.Tab) { delete(t.frames, tab.ID); delete(t.languages, tab.ID) })
	a.Tabs.OnNavigationFinished(func(tab tabs.Tab) {
		if tab.NewPage {
			delete(t.languages, tab.ID)
		}
	})
	a.Shell.AddPart(shell.Part{Snapshot: t.snapshot, Handle: t.handle})
	a.Settings.AddPart(settings.Part{
		Snapshot: func(into map[string]any) { into["translate"] = t.shown() },
		Handle: func(_ engine.TabID, kind string, msg []byte) bool {
			var c struct {
				Lang                string
				Read, Always, Never []string
			}
			json.Unmarshal(msg, &c)
			switch kind {
			case "translateRemove":
				go func() {
					t.m.Remove(c.Lang)
					e.Post(t.sendShown)
				}()
			case "translateLanguages":
				a.Prefs.SetTranslateLanguages(c.Read, c.Always, c.Never)
				t.sendShown()
			default:
				return false
			}
			return true
		},
	})
}

// into is the language pages are translated into.
func (t *translator) into() string {
	if l := t.a.Prefs.All().TranslateInto; l != "" {
		return l
	}
	return t.system
}

// reads says whether the person reads lang: never offered.
func (t *translator) reads(p prefs.Prefs, lang string) bool {
	return lang == t.into() || lang == t.system || slices.Contains(p.TranslateRead, lang)
}

// known says whether the catalogue translates lang, or there is no catalogue yet to say.
func (t *translator) known(lang string) bool {
	ls := t.m.Languages()
	return ls == nil || slices.Contains(ls, lang)
}

// message is a page script's, from one of a tab's frames.
func (t *translator) message(from engine.FormFrame, kind, payload string) {
	switch kind {
	case "ready":
		var r struct {
			Top    bool
			Lang   string
			Sample string
		}
		if json.Unmarshal([]byte(payload), &r) != nil {
			return
		}
		t.ready(from, r.Lang, r.Sample)
	case "blocks":
		var b struct {
			ID     int
			HTML   bool
			Blocks []string
		}
		if json.Unmarshal([]byte(payload), &b) != nil || len(b.Blocks) > 200 {
			return
		}
		t.blocks(from, b.ID, b.HTML, b.Blocks)
	case "done":
		if tr := t.state(from.Tab); tr != nil && tr.State == "translating" {
			t.set(from.Tab, func(tr *tabs.Translation) { tr.State = "translated" })
		}
	}
}

func (t *translator) state(id engine.TabID) *tabs.Translation {
	tab, ok := t.a.Tabs.Get(id)
	if !ok {
		return nil
	}
	return tab.Translate
}

// set changes a tab's translation, a copy of it, so the shells hear.
func (t *translator) set(id engine.TabID, f func(*tabs.Translation)) {
	tr := t.state(id)
	if tr == nil {
		return
	}
	c := *tr
	f(&c)
	t.a.Tabs.SetTranslation(id, &c)
}

// ready is a frame's script ready: kept, and told to translate when its tab is; the tab's
// own frame says the page's language, which is offered or translated at once.
func (t *translator) ready(from engine.FormFrame, declared, sample string) {
	fs := slices.DeleteFunc(t.frames[from.Tab], func(f engine.FormFrame) bool {
		return f.Frame == from.Frame || (from.Top && f.Top)
	})
	t.frames[from.Tab] = append(fs, from)
	if !from.Top {
		if tr := t.state(from.Tab); tr != nil && (tr.State == "translating" || tr.State == "translated") {
			t.e.SendPage(engine.PageTranslate, from, "translate", "{}")
		}
		return
	}
	lang := t.m.Detect(sample, declared)
	t.languages[from.Tab] = lang
	p := t.a.Prefs.All()
	if lang == "" || t.reads(p, lang) || !t.known(lang) {
		t.a.Tabs.SetTranslation(from.Tab, nil)
		return
	}
	tr := &tabs.Translation{From: lang, Into: t.into(), State: "offered"}
	never := !p.TranslateOffer || slices.Contains(p.TranslateNever, lang) ||
		t.a.Sites.Value(from.Origin, sites.Translate) == sites.Never
	if never {
		tr.State = "quiet"
	}
	t.a.Tabs.SetTranslation(from.Tab, tr)
	if !never && slices.Contains(p.TranslateAlways, lang) {
		t.start(from.Tab, lang, tr.Into)
	}
}

// needs are the languages a translation from one into another downloads, English needing
// none.
func needs(from, into string) []string {
	var out []string
	for _, l := range []string{from, into} {
		if l != translate.Pivot {
			out = append(out, l)
		}
	}
	return out
}

// start translates a tab's page, downloading first what it needs.
func (t *translator) start(id engine.TabID, from, into string) {
	if from == into {
		return
	}
	tr := t.state(id)
	if tr == nil {
		tr = &tabs.Translation{}
	}
	if tr.State == "translating" || tr.State == "translated" {
		t.send(id, "original")
	}
	c := *tr
	c.From, c.Into, c.Failed, c.Error, c.Done, c.Total = from, into, "", "", 0, 0
	var missing []string
	for _, l := range needs(from, into) {
		if !t.m.Downloaded(l) {
			missing = append(missing, l)
		}
	}
	if len(missing) == 0 {
		c.State = "translating"
		t.a.Tabs.SetTranslation(id, &c)
		t.send(id, "translate")
		return
	}
	c.State = "downloading"
	t.a.Tabs.SetTranslation(id, &c)
	key := strings.Join(missing, "+")
	if !slices.Contains(t.downloading[key], id) {
		t.downloading[key] = append(t.downloading[key], id)
	}
	if t.cancel[key] != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel[key] = cancel
	go func() {
		var err error
		var before int64
		var failed string
		for _, l := range missing {
			size := t.m.DownloadSize(l)
			err = t.m.Download(ctx, l, func(done, total int64) {
				t.e.Post(func() { t.progress(key, before+done, t.total(missing)) })
			})
			if err != nil {
				failed = l
				break
			}
			before += size
		}
		t.e.Post(func() { t.downloaded(key, failed, err) })
	}()
}

func (t *translator) total(langs []string) int64 {
	var n int64
	for _, l := range langs {
		n += t.m.DownloadSize(l)
	}
	return n
}

func (t *translator) progress(key string, done, total int64) {
	for _, id := range t.downloading[key] {
		t.set(id, func(tr *tabs.Translation) {
			if tr.State == "downloading" {
				tr.Done, tr.Total = done, total
			}
		})
	}
}

// downloaded ends a download: each tab waiting on it translates, or says why not.
func (t *translator) downloaded(key, failed string, err error) {
	ids := t.downloading[key]
	delete(t.downloading, key)
	delete(t.cancel, key)
	if err != nil {
		timeline.Errorf("translate: downloading %s: %v", key, err)
	}
	for _, id := range ids {
		tr := t.state(id)
		if tr == nil || tr.State != "downloading" {
			continue
		}
		switch {
		case errors.Is(err, translate.ErrCancelled):
			t.set(id, func(tr *tabs.Translation) { tr.State, tr.Done, tr.Total = "offered", 0, 0 })
		case err != nil:
			t.set(id, func(tr *tabs.Translation) { tr.State, tr.Failed, tr.Error = "failed", failed, plainError(err) })
		default:
			t.start(id, tr.From, tr.Into)
		}
	}
}

// plainError is why a download failed, in a few plain words, or nothing when that isn't
// known: the shells say which language couldn't be downloaded, and this under it.
func plainError(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "no such host"), strings.Contains(s, "connection refused"),
		strings.Contains(s, "network is unreachable"), strings.Contains(s, "i/o timeout"):
		return "No connection"
	case strings.Contains(s, "no space left"):
		return "Not enough space"
	case strings.Contains(s, "catalogue names"):
		return "The download was damaged"
	}
	return ""
}

// send tells every ready frame of a tab, dropping those whose document has gone.
func (t *translator) send(id engine.TabID, kind string) {
	t.frames[id] = slices.DeleteFunc(t.frames[id], func(f engine.FormFrame) bool {
		return !t.e.SendPage(engine.PageTranslate, f, kind, "{}")
	})
}

// blocks translates a frame's blocks off the main thread, and sends them back.
func (t *translator) blocks(from engine.FormFrame, id int, html bool, blocks []string) {
	tr := t.state(from.Tab)
	if tr == nil || (tr.State != "translating" && tr.State != "translated") {
		return
	}
	src, into := tr.From, tr.Into
	go func() {
		out, err := t.m.Translate(src, into, blocks, html)
		t.e.Post(func() {
			if err != nil {
				timeline.Errorf("translate: %s to %s: %v", src, into, err)
				t.set(from.Tab, func(tr *tabs.Translation) { tr.State, tr.Failed, tr.Error = "failed", "", "" })
				return
			}
			b, _ := json.Marshal(map[string]any{"id": id, "blocks": out})
			t.e.SendPage(engine.PageTranslate, from, "translated", string(b))
		})
	}()
}

// refresh fetches the catalogue when it is due, off the main thread, and tells the shells
// and Settings its languages: a first start has none until it comes.
func (t *translator) refresh() {
	if err := t.m.Refresh(context.Background()); err != nil {
		timeline.Errorf("translate: catalogue: %v", err)
		return
	}
	t.e.Post(func() {
		t.a.Shell.Send(map[string]any{"t": "translateLanguages", "translateLanguages": t.m.Languages()})
		t.sendShown()
	})
}

// The shells' part: the languages to choose from, and what a person does.
func (t *translator) snapshot(into map[string]any) { into["translateLanguages"] = t.m.Languages() }

func (t *translator) handle(_ engine.WindowID, kind string, msg []byte) bool {
	var c struct {
		Tab  engine.TabID
		From string
		Into string
	}
	if !strings.HasPrefix(kind, "translate") {
		return false
	}
	json.Unmarshal(msg, &c)
	tab, ok := t.a.Tabs.Get(c.Tab)
	if !ok {
		return true
	}
	tr := tab.Translate
	switch kind {
	case "translatePage":
		from, into := c.From, c.Into
		if tr != nil {
			from = cmpOr(from, tr.From)
			into = cmpOr(into, tr.Into)
		}
		if from == "" || into == "" {
			return true
		}
		t.start(c.Tab, from, into)
	case "translateOriginal":
		t.send(c.Tab, "original")
		t.set(c.Tab, func(tr *tabs.Translation) { tr.State = "offered" })
	case "translateCancel":
		if tr != nil {
			for key, ids := range t.downloading {
				if slices.Contains(ids, c.Tab) && t.cancel[key] != nil {
					t.cancel[key]()
				}
			}
		}
	case "translateNotNow":
		// Not now leaves the offer where it was, its button still there, and a failure gone.
		t.set(c.Tab, func(tr *tabs.Translation) { tr.State, tr.Failed, tr.Error, tr.Done, tr.Total = "offered", "", "", 0, 0 })
	case "translateNeverLanguage", "translateAlwaysLanguage":
		if tr == nil {
			return true
		}
		p := t.a.Prefs.All()
		always := slices.DeleteFunc(slices.Clone(p.TranslateAlways), func(l string) bool { return l == tr.From })
		never := slices.DeleteFunc(slices.Clone(p.TranslateNever), func(l string) bool { return l == tr.From })
		if kind == "translateNeverLanguage" {
			never = append(never, tr.From)
			t.set(c.Tab, func(tr *tabs.Translation) { tr.State = "quiet" })
		} else {
			always = append(always, tr.From)
			t.start(c.Tab, tr.From, tr.Into)
		}
		t.a.Prefs.SetTranslateLanguages(p.TranslateRead, always, never)
	case "translateNeverSite":
		if o := sites.Origin(tab.URL); o != "" {
			t.a.Sites.Set(o, sites.Translate, sites.Never)
		}
		t.set(c.Tab, func(tr *tabs.Translation) { tr.State = "quiet" })
	}
	return true
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Downloaded is a language on disk, for Settings.
type Downloaded struct {
	Lang string `json:"lang"`
	Size int64  `json:"size"`
}

// shown is Settings' Languages: the languages there are, and those downloaded with their
// sizes.
func (t *translator) shown() map[string]any {
	var have []Downloaded
	for _, l := range t.m.Languages() {
		if l != translate.Pivot && t.m.Downloaded(l) {
			have = append(have, Downloaded{l, t.m.DiskSize(l)})
		}
	}
	return map[string]any{"languages": t.m.Languages(), "downloaded": have, "system": t.system}
}

func (t *translator) sendShown() {
	t.a.Settings.Send(map[string]any{"t": "translate", "translate": t.shown()})
}
