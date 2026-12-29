package abi

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"projectb/engine"
)

// pack lays Go values out the way the adapter does, so a test can fake a crossing.
// The generated structs declare their fields in the adapter's order.
func pack(values ...any) []Value {
	var out []Value
	for _, v := range values {
		out = append(out, packOne(reflect.ValueOf(v))...)
	}
	return out
}

func packOne(v reflect.Value) []Value {
	switch v.Kind() {
	case reflect.Bool:
		return []Value{yes(v.Bool())}
	case reflect.Int, reflect.Int32, reflect.Int64:
		return []Value{{I: v.Int()}}
	case reflect.Float64:
		return []Value{{D: v.Float()}}
	case reflect.String:
		return []Value{{S: v.String()}}
	case reflect.Slice:
		out := []Value{{I: int64(v.Len())}}
		for i := 0; i < v.Len(); i++ {
			out = append(out, packOne(v.Index(i))...)
		}
		return out
	case reflect.Struct:
		var out []Value
		for i := 0; i < v.NumField(); i++ {
			out = append(out, packOne(v.Field(i))...)
		}
		return out
	}
	panic("cannot pack " + v.Kind().String())
}

// adapterRecorder is an engine.Listener that writes down what it hears.
type adapterRecorder struct {
	got []string
	// answer is what NavigationStarting says.
	answer engine.Navigation
}

func (r *adapterRecorder) note(s string) { r.got = append(r.got, s) }
func (r *adapterRecorder) ShellMessage(w engine.WindowID, msg []byte) {
	r.note(fmt.Sprintf("shell %d %s", w, msg))
}
func (r *adapterRecorder) NavigationStarting(tab engine.TabID, nav int64, url string) engine.Navigation {
	r.note("starting " + url)
	return r.answer
}
func (r *adapterRecorder) FrameStarting(tab engine.TabID, page, url string) string { return "" }
func (r *adapterRecorder) NavigationFinished(tab engine.TabID, nav int64, url string) {
	r.note("finished " + url)
}
func (r *adapterRecorder) NetLogFinished(string) {}
func (r *adapterRecorder) NavigationFailed(tab engine.TabID, nav int64, url string, reason engine.Failure, code string, _ engine.LoadDetail) {
	r.note("failed " + url + " " + string(reason))
}
func (r *adapterRecorder) HistoryChanged(tab engine.TabID, back, fwd bool) {
	if back {
		r.note("canGoBack")
	}
}
func (r *adapterRecorder) HistoryListed(tab engine.TabID, entries []engine.HistoryEntry, current int) {
	r.note(fmt.Sprintf("history %d %v at %d", tab, entries, current))
}
func (r *adapterRecorder) TitleChanged(tab engine.TabID, title string) { r.note("title " + title) }
func (r *adapterRecorder) LoadingChanged(tab engine.TabID, loading bool) {
	if loading {
		r.note("loading")
	} else {
		r.note("loaded")
	}
}
func (r *adapterRecorder) ContextMenu(tab engine.TabID, m engine.ContextMenu) {
	r.note(fmt.Sprintf("menu %d %s %s %s", tab, m.Link, m.Src, m.Media))
}
func (r *adapterRecorder) ScrollDirectionChanged(tab engine.TabID, down bool) {
	r.note(fmt.Sprintf("scroll %d %v", tab, down))
}

func (r *adapterRecorder) LoadProgressChanged(tab engine.TabID, progress float64) {
	r.note(fmt.Sprintf("progress %.2f", progress))
}
func (r *adapterRecorder) PageCrashed(tab engine.TabID)          { r.note("crashed") }
func (r *adapterRecorder) DesktopSite(tab engine.TabID, on bool) { r.note(fmt.Sprint("desktop ", on)) }
func (r *adapterRecorder) FaviconChanged(tab engine.TabID, dataURL string) {
	r.note("favicon " + dataURL)
}
func (r *adapterRecorder) TabOpened(opener, tab engine.TabID, url, workspace string, foreground, newWindow, tapped bool) {
	r.note(fmt.Sprint("opened ", url, " in ", workspace, " new window ", newWindow, " tapped ", tapped))
}
func (r *adapterRecorder) MemoryRead(m engine.Memory) { r.note(fmt.Sprintf("memory %+v", m)) }
func (r *adapterRecorder) UnsavedAnswered(tab engine.TabID, on bool) {
	r.note(fmt.Sprintf("unsaved %d %v", tab, on))
}
func (r *adapterRecorder) CloseRequested(tab engine.TabID) { r.note(fmt.Sprintf("close %d", tab)) }
func (r *adapterRecorder) ActivateRequested(tab engine.TabID) {
	r.note(fmt.Sprintf("activate %d", tab))
}
func (r *adapterRecorder) Key(k engine.Key, phase engine.KeyPhase, in engine.Surface) bool {
	r.note(fmt.Sprintf("key %d %d %d %d", k.Code, k.Mods, phase, in))
	return k.Mods&engine.ModCmd != 0
}
func (r *adapterRecorder) ModsChanged(m engine.Mods)        { r.note(fmt.Sprint("mods ", m)) }
func (r *adapterRecorder) MenuChosen(action string)         { r.note("menu " + action) }
func (r *adapterRecorder) MenuList(name string) engine.Menu { r.note("menu list " + name); return nil }
func (r *adapterRecorder) OSBindings(byTitle map[string]engine.Key) {
	r.note(fmt.Sprint("os ", byTitle))
}
func (r *adapterRecorder) DocumentMessage(engine.TabID, []byte, bool, int64) {}

func (r *adapterRecorder) PageMessage(tab engine.TabID, page engine.Page, msg []byte) {
	r.note(fmt.Sprintf("page %d %s %s", tab, page, msg))
}
func (r *adapterRecorder) PickerMessage(w engine.WindowID, msg []byte) {
	r.note(fmt.Sprintf("picker %d %s", w, msg))
}
func (r *adapterRecorder) WindowChanged(w engine.WindowID, s engine.WindowState) {
	r.note(fmt.Sprintf("window %d %gx%g r=%g full=%v", w, s.W, s.H, s.CornerRadius, s.FullScreen))
}
func (r *adapterRecorder) TabFocused(tab engine.TabID) { r.note(fmt.Sprint("focused ", tab)) }
func (r *adapterRecorder) WindowCloseAsked(w engine.WindowID) {
	r.note(fmt.Sprintf("window %d close asked", w))
}
func (r *adapterRecorder) QuitAsked(ends bool)            { r.note(fmt.Sprint("quit asked ", ends)) }
func (r *adapterRecorder) WindowClosed(w engine.WindowID) { r.note(fmt.Sprintf("window %d closed", w)) }
func (r *adapterRecorder) WindowFocused(w engine.WindowID) {
	r.note(fmt.Sprintf("window %d focused", w))
}
func (r *adapterRecorder) ShellCrashed(w engine.WindowID) { r.note(fmt.Sprintf("shell %d crashed", w)) }
func (r *adapterRecorder) ProcessCrashed(p engine.ProcessCrash) {
	r.note(fmt.Sprintf("%s %s %d %d %s", p.Type, p.Status, p.ExitCode, p.PID, p.URL))
}

func (r *adapterRecorder) DownloadTarget(d engine.DownloadRequest) engine.DownloadTarget {
	r.note(fmt.Sprintf("download %d %d %s %s", d.ID, d.Tab, d.URL, d.Name))
	if len(d.Through) > 0 {
		r.note(fmt.Sprintf("through %q", d.Through))
	}
	return engine.DownloadTarget{Path: "/d/" + d.Name}
}
func (r *adapterRecorder) DownloadUpdated(d engine.Download) {
	r.note(fmt.Sprintf("downloaded %d %s %d/%d %q", d.ID, d.Path, d.Received, d.Total, d.Reason))
	if d.Server != "" {
		r.note("from " + d.Server)
	}
}

func (r *adapterRecorder) FileChooser(q engine.FileChooserRequest) engine.FileChooserAnswer {
	r.note(fmt.Sprintf("file chooser %d %d %v", q.Tab, q.Mode, q.Accept))
	return engine.FileChooserAnswer{Allow: true}
}
func (r *adapterRecorder) FilesChosen(tab engine.TabID, count int, folder string) {
	r.note(fmt.Sprintf("files chosen %d %d %s", tab, count, folder))
}

func (r *adapterRecorder) DialogOpened(d engine.Dialog) {
	r.note(fmt.Sprintf("dialog %d %s %s", d.ID, d.Kind, d.Message))
}
func (r *adapterRecorder) PasskeyStep(id engine.DialogID, step, carries string) {
	r.note(fmt.Sprintf("passkey %d %s %s", id, step, carries))
}
func (r *adapterRecorder) DialogClosed(id engine.DialogID) {
	r.note(fmt.Sprintf("dialog closed %d", id))
}

func (r *adapterRecorder) FindReply(tab engine.TabID, request, matches, active int, final bool) {
	r.note(fmt.Sprintf("find %d %d %d/%d %v", tab, request, active, matches, final))
}

func (r *adapterRecorder) PageFullScreen(tab engine.TabID, on bool) {
	r.note(fmt.Sprintf("full screen %d %v", tab, on))
}
func (r *adapterRecorder) Thumbnail(engine.TabID, int64)        {}
func (r *adapterRecorder) FolderChosen(engine.WindowID, string) {}
func (r *adapterRecorder) AppLink(engine.TabID, string)         {}
func (r *adapterRecorder) BadgeSet(engine.Badge)                {}
func (r *adapterRecorder) TabSound(tab engine.TabID, s engine.Sound) {
	r.note(fmt.Sprintf("sound %d %+v", tab, s))
}
func (r *adapterRecorder) SilentPushes(string)                           {}
func (r *adapterRecorder) ManifestChanged(engine.TabID, engine.Manifest) {}
func (r *adapterRecorder) ImageSaved(string, bool)                       {}
func (r *adapterRecorder) SecureDNSChecked(string, bool)                 {}
func (r *adapterRecorder) HostResolved(int64, []string, string)          {}
func (r *adapterRecorder) Fetched(f engine.Fetched) {
	r.note(fmt.Sprintf("fetched %+v", f))
}
func (r *adapterRecorder) SiteDataListed(string, []engine.SiteData)                {}
func (r *adapterRecorder) IsPageFullScreen(engine.TabID) bool                      { return false }
func (r *adapterRecorder) DownloadNotificationCommand(int, engine.DownloadCommand) {}
func (r *adapterRecorder) DownloadPublished(string, string)                        {}

func (r *adapterRecorder) PermissionRequested(p engine.PermissionRequest) {
	r.note(fmt.Sprintf("permission %d tab %d %s %v gesture=%v", p.ID, p.Tab, p.Origin, p.Kinds, p.Gesture))
}
func (r *adapterRecorder) PermissionStatusOf(tab engine.TabID, origin, kind string) engine.PermissionStatus {
	r.note(fmt.Sprintf("status tab %d %s %s", tab, origin, kind))
	return engine.PermissionAsk
}
func (r *adapterRecorder) NotificationShown(n engine.Notification) bool {
	r.note(fmt.Sprintf("notification %s %s %s %q %q", n.ID, n.Origin, n.Page, n.Title, n.Body))
	return true
}
func (r *adapterRecorder) NotificationClosed(id string) { r.note("closed " + id) }
func (r *adapterRecorder) CertificateError(tab engine.TabID, e engine.CertificateError) bool {
	r.note(fmt.Sprintf("certificate %d %s %s main=%v passable=%v other=%s chain=%s", tab, e.URL, e.Reason, e.MainFrame, e.Passable, e.OtherHost, chainNames(e.Chain)))
	return false
}
func (r *adapterRecorder) HTTPSFailed(engine.TabID, int64, string, engine.HTTPSWhy) bool {
	return false
}
func (r *adapterRecorder) SparksFor(tab engine.TabID, url string, mainFrame bool) []engine.Script {
	r.note(fmt.Sprintf("sparks %d %s main=%v", tab, url, mainFrame))
	return []engine.Script{{ID: "ab12cd34", Source: "1", RunAt: "document-end"}}
}
func (r *adapterRecorder) AdBlocked(tab engine.TabID) { r.note(fmt.Sprintf("ad %d", tab)) }
func (r *adapterRecorder) PageScriptMessage(world int, from engine.FormFrame, kind, payload string) {
	r.note(fmt.Sprintf("page %d %+v %s %s", world, from, kind, payload))
}

func (r *adapterRecorder) PrintRequested(tab engine.TabID) bool {
	r.note(fmt.Sprintf("print %d", tab))
	return true
}
func (r *adapterRecorder) ConnectionChanged(tab engine.TabID, c engine.Connection) {
	r.note(fmt.Sprintf("connection %d %d %s chain=%s", tab, c.State, c.Reason, chainNames(c.Chain)))
}
func (r *adapterRecorder) DevToolsCommand(method string, params []byte) (any, error) {
	r.note("devtools " + method + " " + string(params))
	switch method {
	case "ProjectB.echo":
		return json.RawMessage(params), nil
	case "ProjectB.fail":
		return nil, errors.New("it failed")
	}
	return nil, engine.ErrUnknownCommand
}

func wired(t *testing.T) (*Events, *adapterRecorder) {
	t.Helper()
	e, r := New(), &adapterRecorder{}
	e.Listen(r)
	return e, r
}

// The adapter's events reach the listener with no subscription, and are counted.
func TestAdapterEventsReachTheListener(t *testing.T) {
	h, r := wired(t)
	h.Dispatch(TabOpened, []Value{{I: 0}, {I: 2}, {S: "https://p.test/"}, {S: "a1b2c3d4"}, {I: 1}, {I: 1}, {I: 0}})
	h.Dispatch(WindowChanged, []Value{{I: 2}, {D: 1100}, {D: 700}, {D: 1}, {D: 2}, {D: 3}, {D: 4}, {D: 20}, {I: 1}})
	h.Dispatch(ShellCrashed, []Value{{I: 2}})
	h.Dispatch(ShellMessage, []Value{{I: 2}, {S: `{"t":"ready"}`}})
	h.Dispatch(PageMessage, []Value{{I: 2}, {S: "history"}, {S: `{"t":"ready"}`}})
	h.Dispatch(PickerMessage, []Value{{I: 2}, {S: `{"t":"open"}`}})
	h.Dispatch(WindowFocused, []Value{{I: 2}})
	h.Dispatch(WindowClosed, []Value{{I: 2}})
	h.Dispatch(ProcessCrashed, []Value{{S: "renderer"}, {S: "crashed"}, {I: 11}, {I: 42}, {S: "https://p.test/"}})
	if !reflect.DeepEqual(r.got, []string{"opened https://p.test/ in a1b2c3d4 new window true tapped false", "window 2 1100x700 r=20 full=true", "shell 2 crashed", `shell 2 {"t":"ready"}`, `page 2 history {"t":"ready"}`, `picker 2 {"t":"open"}`, "window 2 focused", "window 2 closed", "renderer crashed 11 42 https://p.test/"}) {
		t.Fatalf("got %v", r.got)
	}
	if h.Counts()["engine.TabOpened"] != 1 {
		t.Fatalf("counts %v", h.Counts())
	}
}

// A download's news carries why a failed one failed, last.
func TestADownloadsFailureSaysWhy(t *testing.T) {
	h, r := wired(t)
	h.Dispatch(DownloadUpdated, pack(4, "/d/f.zip", "https://a.test/f.zip", "application/zip", 3, 500, 1000, false, "connection", "https://a.test/page"))
	if want := []string{`downloaded 4 /d/f.zip 500/1000 "connection"`}; !reflect.DeepEqual(r.got, want) {
		t.Fatalf("got %v", r.got)
	}
}

// A finished download says which server it came from, and a fetch how it ended.
func TestADownloadsServerAndAFetchsEnd(t *testing.T) {
	h, r := wired(t)
	h.Dispatch(DownloadUpdated, pack(4, "/d/v.m3u8", "https://a.test/v.m3u8", "application/vnd.apple.mpegurl", 1, 500, 500, false, "", "https://a.test/page", "203.0.113.7"))
	h.Dispatch(Fetched, pack(9, 1, 0, 2, "http://192.168.1.1/k", "", ""))
	h.Dispatch(Fetched, pack(10, 0, 200, 3, "https://cdn.test/1.ts", "video/mp2t", "one.ts"))
	want := []string{`downloaded 4 /d/v.m3u8 500/500 ""`, "from 203.0.113.7",
		"fetched {ID:9 Outcome:1 Status:0 Space:2 URL:http://192.168.1.1/k Mime: Name:}",
		"fetched {ID:10 Outcome:0 Status:200 Space:3 URL:https://cdn.test/1.ts Mime:video/mp2t Name:one.ts}"}
	if !reflect.DeepEqual(r.got, want) {
		t.Fatalf("got %q", r.got)
	}
}

func TestDevToolsCommandsAnswerWithTheirResultOrError(t *testing.T) {
	h, _ := wired(t)
	for _, c := range []struct{ method, params, answer string }{
		{"ProjectB.echo", `{"a":1}`, `{"result":{"a":1}}`},
		{"ProjectB.fail", `{}`, `{"error":{"code":-32000,"message":"it failed"}}`},
	} {
		v, ok := h.Dispatch(DevToolsCommand, pack(c.method, c.params))
		if !ok || v.S != c.answer {
			t.Errorf("%s: %v %q, want %q", c.method, ok, v.S, c.answer)
		}
	}
	if _, ok := h.Dispatch(DevToolsCommand, pack("ProjectB.nothing", `{}`)); ok {
		t.Error("an unknown command was answered, not left to the engine")
	}
}

func TestPermissionRequestsAndReadsReachTheListener(t *testing.T) {
	h, r := wired(t)
	h.Dispatch(PermissionRequested, pack(7, 3, "https://meet.test", "camera,microphone", true))
	v, ok := h.Dispatch(PermissionStatusOf, pack(3, "https://meet.test", "notifications"))
	if !ok || v.I != int64(engine.PermissionAsk) {
		t.Fatalf("the status read answered %v %v", ok, v)
	}
	want := []string{"permission 7 tab 3 https://meet.test [camera microphone] gesture=true", "status tab 3 https://meet.test notifications"}
	if !reflect.DeepEqual(r.got, want) {
		t.Fatalf("got %v", r.got)
	}
}

func TestNotificationsReachTheListener(t *testing.T) {
	h, r := wired(t)
	v, ok := h.Dispatch(NotificationShown, pack("n1", "https://chat.test", "https://chat.test/room", "Ana", "hello"))
	if !ok || v.I != 1 {
		t.Fatalf("show answered %v %v", ok, v)
	}
	h.Dispatch(NotificationClosed, pack("n1"))
	want := []string{`notification n1 https://chat.test https://chat.test/room "Ana" "hello"`, "closed n1"}
	if !reflect.DeepEqual(r.got, want) {
		t.Fatalf("got %v", r.got)
	}
}

// The chain comes as the engine's JSON (engine/browser/certificates.h); "" and JSON Go can't
// read are no chain.
func TestAConnectionChangeReachesTheListener(t *testing.T) {
	h, r := wired(t)
	h.Dispatch(ConnectionChanged, pack(3, int(engine.ConnectionInsecure), "certificate", chainJSON))
	h.Dispatch(ConnectionChanged, pack(3, int(engine.ConnectionSecure), "", ""))
	h.Dispatch(ConnectionChanged, pack(3, int(engine.ConnectionSecure), "", "{"))
	want := []string{"connection 3 2 certificate chain=a.test<Example CA(4A7F)", "connection 3 1  chain=", "connection 3 1  chain="}
	if !reflect.DeepEqual(r.got, want) {
		t.Fatalf("got %v", r.got)
	}
}

func TestACertificateErrorAsksTheListener(t *testing.T) {
	h, r := wired(t)
	v, ok := h.Dispatch(CertificateError, pack(3, "https://a.test/", "wrong-host", true, true, "www.a.test", chainJSON))
	if !ok || v.I != 0 {
		t.Fatalf("answered %v %v", ok, v)
	}
	if !reflect.DeepEqual(r.got, []string{"certificate 3 https://a.test/ wrong-host main=true passable=true other=www.a.test chain=a.test<Example CA(4A7F)"}) {
		t.Fatalf("got %v", r.got)
	}
}

const chainJSON = `[{"subject":"a.test","issuer":"Example CA","notBefore":1,"notAfter":2,"serial":"01","sha256":"4A7F","key":"ecdsa","keyBits":256,"names":["a.test"]}]`

func chainNames(c []engine.Cert) string {
	var b strings.Builder
	for _, e := range c {
		fmt.Fprintf(&b, "%s<%s(%s)", e.Subject, e.Issuer, e.SHA256)
	}
	return b.String()
}

func TestAFrameAsksForItsSparksAndAnAdBlockIsTold(t *testing.T) {
	h, r := wired(t)
	v, ok := h.Dispatch(SparksFor, pack(3, "https://a.test/", true))
	if !ok || v.S != `[{"id":"ab12cd34","source":"1","runAt":"document-end"}]` {
		t.Fatalf("answered %v %q", ok, v.S)
	}
	h.Dispatch(AdBlocked, pack(3))
	if !reflect.DeepEqual(r.got, []string{"sparks 3 https://a.test/ main=true", "ad 3"}) {
		t.Fatalf("got %v", r.got)
	}
}

func TestAPageAsksToPrint(t *testing.T) {
	h, r := wired(t)
	v, ok := h.Dispatch(PrintRequested, pack(3))
	if !ok || v.I != 1 {
		t.Fatalf("answered %v %v", ok, v)
	}
	if !reflect.DeepEqual(r.got, []string{"print 3"}) {
		t.Fatalf("got %v", r.got)
	}
}

// A page script's message comes with its world and the frame as the engine knows it: its
// bits are the tab's own frame, a frame of another origin above it, no origin of its own,
// and https with a certificate that checks.
func TestAPageScriptsMessageComesStamped(t *testing.T) {
	h, r := wired(t)
	h.Dispatch(PageScriptMessage, pack(engine.PageTranslate, 3, "frame-9", "doc-4", "https://pay.test", 2|8, 40, 300, "pressed", `{"ref":"f1"}`))
	want := `page 1 {Tab:3 Frame:frame-9 Document:doc-4 Origin:https://pay.test Top:false CrossOrigin:true Opaque:false Secure:true X:40 Y:300} pressed {"ref":"f1"}`
	if !reflect.DeepEqual(r.got, []string{want}) {
		t.Fatalf("got %v", r.got)
	}
}

// A tab's history, as list_history answers it: the tab, the entry shown, and the entries,
// oldest first.
func TestATabsHistoryReachesTheListener(t *testing.T) {
	h, r := wired(t)
	h.Dispatch(HistoryListed, pack(3, 1, `[{"url":"https://a.test/","title":"A"},{"url":"https://b.test/","title":""}]`))
	if want := []string{"history 3 [{https://a.test/ A} {https://b.test/ }] at 1"}; !reflect.DeepEqual(r.got, want) {
		t.Fatalf("got %v", r.got)
	}
}

func TestAManifestCrossesWithItsIcons(t *testing.T) {
	r := &recorder{}
	h := New()
	h.Listen(r)
	h.Dispatch(ManifestChanged, pack(3, "https://a.test/p", "https://a.test/", "Recipes", "Cook", "https://a.test/home", true, "https://a.test/", "standalone", "#c2410c",
		"512 1 https://a.test/512.png\n0 0 https://a.test/mask.svg\n"))
	h.Dispatch(ManifestChanged, pack(3, "", "", "", "", "", false, "", "", "", ""))
	want := []engine.Manifest{{
		Page: "https://a.test/p", ID: "https://a.test/", Name: "Recipes", ShortName: "Cook", Start: "https://a.test/home", StartGiven: true,
		Scope: "https://a.test/", Display: "standalone", Theme: "#c2410c",
		Icons: []engine.ManifestIcon{{URL: "https://a.test/512.png", Size: 512, Plain: true}, {URL: "https://a.test/mask.svg"}},
	}, {}}
	if !reflect.DeepEqual(r.manifests, want) {
		t.Fatalf("heard %+v", r.manifests)
	}
}

func TestABadgeCrosses(t *testing.T) {
	r := &recorder{}
	h := New()
	h.Listen(r)
	h.Dispatch(BadgeSet, pack("w2", "https://a.test/", true, 7))
	h.Dispatch(BadgeSet, pack("", "https://a.test/p", false, -1))
	want := []engine.Badge{{Workspace: "w2", URL: "https://a.test/", Worker: true, Count: 7}, {URL: "https://a.test/p", Count: -1}}
	if !reflect.DeepEqual(r.badges, want) {
		t.Fatalf("heard %+v", r.badges)
	}
}

func TestSilentPushesCross(t *testing.T) {
	r := &recorder{}
	h := New()
	h.Listen(r)
	h.Dispatch(SilentPushes, pack("https://a.test"))
	if !reflect.DeepEqual(r.silent, []string{"https://a.test"}) {
		t.Fatalf("heard %q", r.silent)
	}
}

// The window's own close button and the OS's quit cross, and close nothing themselves.
func TestAskedClosesCross(t *testing.T) {
	r := &adapterRecorder{}
	h := New()
	h.Listen(r)
	h.Dispatch(WindowCloseAsked, pack(int64(2)))
	h.Dispatch(QuitAsked, pack(int64(1)))
	if got := r.got; len(got) != 2 || got[0] != "window 2 close asked" || got[1] != "quit asked true" {
		t.Fatalf("heard %q", got)
	}
}

func TestTabSoundCrosses(t *testing.T) {
	r := &adapterRecorder{}
	h := New()
	h.Listen(r)
	h.Dispatch(TabSound, pack(int64(3), true, false, true))
	if got, want := fmt.Sprint(r.got), "[sound 3 {Audible:true Muted:false Floating:true}]"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
