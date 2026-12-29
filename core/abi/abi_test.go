package abi

import (
	"fmt"
	"reflect"
	"testing"

	"projectb/engine"
)

// recorder writes down the events it hears. The rest of engine.Listener is not called
// here.
type recorder struct {
	engine.Listener
	got        []string
	answer     engine.Navigation
	fullScreen bool
	manifests  []engine.Manifest
	badges     []engine.Badge
	silent     []string
}

func (r *recorder) note(format string, args ...any) {
	r.got = append(r.got, fmt.Sprintf(format, args...))
}
func (r *recorder) NavigationStarting(tab engine.TabID, nav int64, url string) engine.Navigation {
	r.note("starting %d %d %s", tab, nav, url)
	return r.answer
}
func (r *recorder) FrameStarting(tab engine.TabID, page, url string) string {
	r.note("frame %d in %s to %s", tab, page, url)
	if url == "http://bad.example/" {
		return "<p>stopped"
	}
	return ""
}
func (r *recorder) NavigationFinished(tab engine.TabID, nav int64, url string) {
	r.note("finished %d %d %s", tab, nav, url)
}
func (r *recorder) NavigationFailed(tab engine.TabID, nav int64, url string, why engine.Failure, code string, d engine.LoadDetail) {
	r.note("failed %d %d %s %s %s %s %v", tab, nav, url, why, code, d.Connection, d.Chain)
}
func (r *recorder) NetLogFinished(path string) { r.note("netlog %s", path) }
func (r *recorder) HTTPSFailed(tab engine.TabID, nav int64, url string, why engine.HTTPSWhy) bool {
	r.note("https failed %d %d %s %s", tab, nav, url, why)
	return url == "http://old.example/"
}
func (r *recorder) HistoryChanged(tab engine.TabID, back, forward bool) {
	r.note("history %d %v %v", tab, back, forward)
}
func (r *recorder) TitleChanged(tab engine.TabID, title string) { r.note("title %d %s", tab, title) }
func (r *recorder) LoadingChanged(tab engine.TabID, loading bool) {
	r.note("loading %d %v", tab, loading)
}
func (r *recorder) LoadProgressChanged(tab engine.TabID, progress float64) {
	r.note("progress %d %.2f", tab, progress)
}
func (r *recorder) ContextMenu(tab engine.TabID, m engine.ContextMenu) {
	r.note("menu %d %+v", tab, m)
}
func (r *recorder) ScrollDirectionChanged(tab engine.TabID, down bool) {
	r.note("scroll %d %v", tab, down)
}
func (r *recorder) TabFocused(tab engine.TabID)           { r.note("focused %d", tab) }
func (r *recorder) PageCrashed(tab engine.TabID)          { r.note("crashed %d", tab) }
func (r *recorder) DesktopSite(tab engine.TabID, on bool) { r.note("desktop %d %v", tab, on) }
func (r *recorder) CloseRequested(tab engine.TabID)       { r.note("close %d", tab) }
func (r *recorder) ActivateRequested(tab engine.TabID)    { r.note("activate %d", tab) }
func (r *recorder) Key(k engine.Key, phase engine.KeyPhase, in engine.Surface) bool {
	r.note("key %d %d %d %d", k.Code, k.Mods, phase, in)
	return k.Mods&engine.ModCmd != 0
}
func (r *recorder) FindReply(tab engine.TabID, request, matches, active int, final bool) {
	r.note("find %d %d %d/%d %v", tab, request, active, matches, final)
}
func (r *recorder) PageFullScreen(tab engine.TabID, on bool) {
	r.note("full screen %d %v", tab, on)
	r.fullScreen = on
}
func (r *recorder) IsPageFullScreen(engine.TabID) bool { return r.fullScreen }
func (r *recorder) Thumbnail(tab engine.TabID, revision int64) {
	r.note("thumbnail %d %d", tab, revision)
}
func (r *recorder) FolderChosen(w engine.WindowID, path string) {
	r.note("folder %d %s", w, path)
}
func (r *recorder) AppLink(tab engine.TabID, url string) { r.note("app link %d %s", tab, url) }
func (r *recorder) Fetched(f engine.Fetched)             { r.note("fetched %d %d", f.ID, f.Outcome) }
func (r *recorder) BadgeSet(b engine.Badge)              { r.badges = append(r.badges, b) }
func (r *recorder) MemoryRead(m engine.Memory)           { r.note("memory %+v", m) }
func (r *recorder) DocumentMessage(tab engine.TabID, data []byte, binary bool, presses int64) {
	r.note("document %d %s %v %d", tab, data, binary, presses)
}
func (r *recorder) UnsavedAnswered(tab engine.TabID, on bool) { r.note("unsaved %d %v", tab, on) }
func (r *recorder) TabSound(tab engine.TabID, s engine.Sound) { r.note("sound %d %+v", tab, s) }
func (r *recorder) SilentPushes(origin string)                { r.silent = append(r.silent, origin) }
func (r *recorder) ManifestChanged(tab engine.TabID, m engine.Manifest) {
	r.manifests = append(r.manifests, m)
}
func (r *recorder) ImageSaved(path string, ok bool) {
	r.note("image saved %s %v", path, ok)
}

func (r *recorder) DownloadNotificationCommand(id int, c engine.DownloadCommand) {
	r.note("download notification %d %d", id, c)
}

func (r *recorder) DownloadPublished(path, address string) {
	r.note("download published %s %s", path, address)
}

func listening() (*Events, *recorder) {
	e, r := New(), &recorder{}
	e.Listen(r)
	return e, r
}

func i(n int64) Value   { return Value{I: n} }
func s(t string) Value  { return Value{S: t} }
func d(f float64) Value { return Value{D: f} }

// Each event that only informs becomes the Listener call of its name, with its values in
// the order pb_abi.h lists them.
func TestEachEventReachesTheListener(t *testing.T) {
	e, r := listening()
	for _, c := range []struct {
		id   Event
		args []Value
		want string
	}{
		{NavigationFinished, []Value{i(3), i(41), s("https://a.test/")}, "finished 3 41 https://a.test/"},
		{NavigationFailed, []Value{i(3), i(42), s("https://x.test/"), s("not-found"), s("ERR_NAME_NOT_RESOLVED")}, "failed 3 42 https://x.test/ not-found ERR_NAME_NOT_RESOLVED  []"},
		{NavigationFailed, []Value{i(3), i(43), s("https://x.test/"), s("other"), s("ERR_QUIC_PROTOCOL_ERROR"), s(`{"connection":"h3","chain":["http://x.test/","https://x.test/"]}`)}, "failed 3 43 https://x.test/ other ERR_QUIC_PROTOCOL_ERROR h3 [http://x.test/ https://x.test/]"},
		{NetLogFinished, []Value{s("/p/netlog.json")}, "netlog /p/netlog.json"},
		{HistoryChanged, []Value{i(3), i(1), i(0)}, "history 3 true false"},
		{TitleChanged, []Value{i(3), s("A")}, "title 3 A"},
		{LoadingChanged, []Value{i(3), i(1)}, "loading 3 true"},
		{LoadingChanged, []Value{i(3), i(0)}, "loading 3 false"},
		{LoadProgressChanged, []Value{i(2), d(0.4)}, "progress 2 0.40"},
		{ScrollDirectionChanged, []Value{i(2), i(1)}, "scroll 2 true"},
		{ScrollDirectionChanged, []Value{i(2), i(0)}, "scroll 2 false"},
		{TabFocused, []Value{i(5)}, "focused 5"},
		{PageCrashed, []Value{i(5)}, "crashed 5"},
		{CloseRequested, []Value{i(4)}, "close 4"},
		{UnsavedAnswered, []Value{i(4), i(1)}, "unsaved 4 true"},
		{DocumentMessage, []Value{i(4), i(1), s("%PDF"), i(3)}, "document 4 %PDF true 3"},
		{MemoryRead, []Value{s(`{"computer":17179869184,"processes":[{"kind":"renderer","bytes":1048576,"tabs":[1,2],"pages":[1],"sites":["a.test"]}]}`)}, "memory {Computer:17179869184 Processes:[{Kind:renderer Bytes:1048576 Tabs:[1 2] Pages:[1] Sites:[a.test]}]}"},
		// The engine's numbers are doubles, and it has to write them whole: with ".0", as it did
		// in its first run (docs/fragility.md, 2026-12-25), the reading is lost.
		{MemoryRead, []Value{s(`{"computer":274877906944,"processes":[{"bytes":157286400,"kind":"browser","pages":[],"sites":[],"tabs":[]}]}`)}, "memory {Computer:274877906944 Processes:[{Kind:browser Bytes:157286400 Tabs:[] Pages:[] Sites:[]}]}"},
		{MemoryRead, []Value{s(`{"computer":274877906944.0,"processes":[]}`)}, "memory {Computer:0 Processes:[]}"},
		{MemoryRead, []Value{s("no json")}, "memory {Computer:0 Processes:[]}"},
		{ActivateRequested, []Value{i(5)}, "activate 5"},
		{FindReply, []Value{i(2), i(7), i(12), i(3), i(1)}, "find 2 7 3/12 true"},
		{PageFullScreen, []Value{i(2), i(1)}, "full screen 2 true"},
		{Thumbnail, []Value{i(2), i(5)}, "thumbnail 2 5"},
		{FolderChosen, []Value{i(1), s("/Users/me/Vivaldi")}, "folder 1 /Users/me/Vivaldi"},
		{AppLink, []Value{i(2), s("project-b://sync?address=x")}, "app link 2 project-b://sync?address=x"},
		{DownloadAction, []Value{i(3), i(2)}, "download notification 3 2"},
		{DownloadPublished, []Value{s("/data/files/a.pdf"), s("content://media/external/downloads/7")}, "download published /data/files/a.pdf content://media/external/downloads/7"},
	} {
		r.got = nil
		if _, answered := e.Dispatch(c.id, c.args); answered {
			t.Errorf("%s was answered", names[c.id])
		}
		if !reflect.DeepEqual(r.got, []string{c.want}) {
			t.Errorf("%s: got %q, want %q", names[c.id], r.got, c.want)
		}
	}
}

// The gate's answer is the app's: 1 lets the navigation go on, 0 blocks it, and 2 drops
// it, the app having taken the address to another tab.
func TestTheGateAnswersWithTheAppsDecision(t *testing.T) {
	e, r := listening()
	args := []Value{i(2), i(41), s("https://blocked.test/")}
	for _, c := range []struct {
		answer engine.Navigation
		want   int64
	}{{engine.NavigationProceed, 1}, {engine.NavigationBlock, 0}, {engine.NavigationElsewhere, 2}, {engine.NavigationUpgrade, 3}} {
		r.answer = c.answer
		if v, ok := e.Dispatch(NavigationStarting, args); !ok || v.I != c.want {
			t.Fatalf("for %v: %v %v", c.answer, v, ok)
		}
	}
	if len(r.got) != 4 || r.got[0] != "starting 2 41 https://blocked.test/" {
		t.Fatalf("got %q", r.got)
	}
}

// A frame's navigation asks with the tab's page and its own address, and is answered with the
// page to show instead, or nothing.
func TestAFrameAsksAndIsAnsweredWithAPage(t *testing.T) {
	e, r := listening()
	for u, want := range map[string]string{"http://bad.example/": "<p>stopped", "http://good.example/": ""} {
		r.got = nil
		v, ok := e.Dispatch(FrameStarting, []Value{i(2), s("https://page.example/"), s(u)})
		if !ok || v.S != want || len(r.got) != 1 || r.got[0] != "frame 2 in https://page.example/ to "+u {
			t.Fatalf("%s: %v %v %q", u, v, ok, r.got)
		}
	}
}

// An upgraded navigation's failed https try asks the app, with its http address and why;
// its answer is the event's.
func TestAFailedHTTPSTryAsksTheApp(t *testing.T) {
	e, r := listening()
	for u, want := range map[string]int64{"http://old.example/": 1, "http://shop.example/": 0} {
		r.got = nil
		v, ok := e.Dispatch(HTTPSFailed, []Value{i(4), i(9), s(u), s("certificate")})
		if !ok || v.I != want || len(r.got) != 1 || r.got[0] != "https failed 4 9 "+u+" certificate" {
			t.Fatalf("%s: %v %v %q", u, v, ok, r.got)
		}
	}
}

// The recorder takes any Cmd key: the app's answer is the event's.
func TestKeysReachTheAppWithItsAnswer(t *testing.T) {
	e, r := listening()
	key := func(code int64, mods engine.Mods, phase engine.KeyPhase, in engine.Surface) int64 {
		v, ok := e.Dispatch(Key, []Value{i(code), i(int64(mods)), i(int64(phase)), i(int64(in))})
		if !ok {
			t.Fatal("a key got no answer")
		}
		return v.I
	}
	if key('W', engine.ModCmd|engine.ModShift, engine.KeyBeforePage, engine.SurfacePage) != 1 {
		t.Error("Cmd+Shift+W before the page was not used")
	}
	if key('W', 0, engine.KeyBeforePage, engine.SurfacePage) != 0 {
		t.Error("a W the app didn't want was taken from the page")
	}
	if key('L', engine.ModCmd, engine.KeyUnhandled, engine.SurfaceShell) != 1 {
		t.Error("Cmd+L after the shell was not used")
	}
	want := []string{"key 87 12 1 1", "key 87 0 1 1", "key 76 8 2 2"}
	if !reflect.DeepEqual(r.got, want) {
		t.Fatalf("got %q, want %q", r.got, want)
	}
}

// A right click in a tab is the shell's to show, wherever it was, and the engine is told
// so.
func TestARightClickIsTheShells(t *testing.T) {
	e, r := listening()
	v, ok := e.Dispatch(ContextMenu, []Value{i(2), d(10), d(20), s("https://a.test/"), s("A"), s("https://a.test/i.png"), s("image"), s("words"), i(1), s("https://b.test/"), i(7), i(1), s("wrods"), s("words\nrods")})
	if !ok || v.I != 1 {
		t.Fatalf("answer %v %v", v, ok)
	}
	want := fmt.Sprintf("menu 2 %+v", engine.ContextMenu{X: 10, Y: 20, Link: "https://a.test/", LinkText: "A", Src: "https://a.test/i.png", Media: "image", Selection: "words", Editable: true, FrameURL: "https://b.test/", FrameID: 7, Subframe: true, Misspelt: "wrods", Suggestions: []string{"words", "rods"}})
	if !reflect.DeepEqual(r.got, []string{want}) {
		t.Fatalf("got %q, want %q", r.got, want)
	}
	if v, ok := e.Dispatch(ContextMenu, []Value{i(2), d(0), d(0), s(""), s(""), s(""), s(""), s("words"), i(0), s(""), i(0), i(0), s(""), s("")}); !ok || v.I != 1 {
		t.Fatalf("a right click on text: %v %v", v, ok)
	}
}

// On a phone only a long press on a link or an image is the shell's; one on text is left
// to the engine.
func TestALongPressOnTextStaysThePlatforms(t *testing.T) {
	linksAndImagesOnly = true
	t.Cleanup(func() { linksAndImagesOnly = false })
	e, r := listening()
	ask := func(link, src, selection string) int64 {
		v, ok := e.Dispatch(ContextMenu, []Value{i(2), d(0), d(0), s(link), s(""), s(src), s(""), s(selection), i(0), s(""), i(0), i(0), s(""), s("")})
		if !ok {
			t.Fatal("no answer")
		}
		return v.I
	}
	if ask("https://a.test/", "", "") != 1 || ask("", "https://a.test/i.png", "") != 1 || ask("", "", "words") != 0 {
		t.Fatalf("answers wrong, got %q", r.got)
	}
	if len(r.got) != 2 {
		t.Fatalf("got %q", r.got)
	}
}

// The engine asks whether a page has the screen, and hears what the app last decided.
func TestTheEngineAsksWhetherAPageIsFullScreen(t *testing.T) {
	e, _ := listening()
	if v, ok := e.Dispatch(IsPageFullScreen, []Value{i(2)}); !ok || v.I != 0 {
		t.Fatalf("before: %v %v", v, ok)
	}
	e.Dispatch(PageFullScreen, []Value{i(2), i(1)})
	if v, ok := e.Dispatch(IsPageFullScreen, []Value{i(2)}); !ok || v.I != 1 {
		t.Fatalf("after: %v %v", v, ok)
	}
}

// An event before anyone listens is dropped, and a question then has no answer, so the
// engine does what it would have.
func TestEventsBeforeAListenerAreDropped(t *testing.T) {
	e := New()
	if _, ok := e.Dispatch(NavigationStarting, []Value{i(1), i(1), s("https://a.test/")}); ok {
		t.Fatal("answered with nobody listening")
	}
	e.Dispatch(TitleChanged, []Value{i(1), s("A")})
	if e.Counts()["engine.TitleChanged"] != 1 {
		t.Fatalf("counts %v", e.Counts())
	}
}

// Has holds for every adapter event, and not for content's hooks, which start at 100.
func TestHasIsTheRangeOfTheseEvents(t *testing.T) {
	for id, want := range map[int32]bool{0: false, 1: true, 59: true, 60: true, 79: true, 99: true, 100: false} {
		if Has(id) != want {
			t.Errorf("Has(%d) = %v", id, !want)
		}
	}
}
