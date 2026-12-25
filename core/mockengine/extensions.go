//go:build extensions

package mockengine

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"projectb/engine"
)

// extensionRuntime is the mock engine's fake extension runtime. It reads a package's
// manifest as the real engine does and keeps the list of what is installed, but runs no
// JavaScript: a test calls an API as an extension would, with Call, and reads back the
// events and the popup the app asked for.
type extensionRuntime struct {
	listener engine.ExtensionsListener
	list     []engine.Extension
	nextID   int64
	// prompts are the installs waiting for an answer.
	prompts map[int64]install
	// fromStore are the extensions whose package came from the store, by id, and agreed
	// what the user agreed to of each package.
	fromStore map[string]bool
	agreed    map[string][]string
	// failing are the extensions whose background can't start, by id, each time one is added
	// or turned on.
	failing map[string]bool
	// pressed is the site a person pressed something of an extension's on, by the extension's id
	// and the tab.
	pressed map[string]string

	// Written on the main thread, read by a test's goroutines.
	mu     sync.Mutex
	events []Event
	popup  *Popup
	// popupOver is the window the popup is over.
	popupOver engine.WindowID
	choose    string

	// store is the folder of the store's packages, crx/<id>_<version>.crx, as
	// tools/fetch-extensions.sh and tools/pack-test-extension.py fill .tools/extensions.
	store string
	// hold keeps an install from the store from ending until a test lets it go, as one
	// waiting on a store that doesn't answer; held are those it keeps.
	hold bool
	held []string
}

type install struct {
	path  string
	ext   engine.Extension
	store bool
	// allow marks the question an update's new permissions ask, for an extension installed.
	allow bool
	// more is what the extension asks for itself, while it runs.
	more []string
}

// Event is one event the app fired in an extension.
type Event struct {
	Extension string          `json:"extension"`
	Name      string          `json:"name"`
	Args      json.RawMessage `json:"args"`
}

// Popup is the popup the app has open.
type Popup struct {
	Extension string      `json:"extension"`
	URL       string      `json:"url"`
	Anchor    engine.Rect `json:"anchor"`
}

// Answer is what the app answered a call with.
type Answer struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error"`
}

func (e *Engine) SetExtensionsListener(l engine.ExtensionsListener) {
	e.extensions.listener = l
	e.extensions.prompts = map[int64]install{}
	e.extensions.fromStore = map[string]bool{}
	e.extensions.agreed = map[string][]string{}
	e.extensions.failing = map[string]bool{}
	e.extensions.pressed = map[string]string{}
}

// InstallExtension reads the package and asks before adding it, as the real engine does.
func (e *Engine) InstallExtension(path string) { e.installPackage(path, path) }

// SetExtensionStore names the folder InstallExtensionFromStore takes packages from.
func (e *Engine) SetExtensionStore(dir string) { e.extensions.store = dir }

// HoldStoreInstalls keeps installs from the store from ending, while on, as a store that
// doesn't answer; turned off, those held go on.
func (e *Engine) HoldStoreInstalls(on bool) {
	e.extensions.hold = on
	if !on {
		held := e.extensions.held
		e.extensions.held = nil
		for _, id := range held {
			e.InstallExtensionFromStore(id)
		}
	}
}

// InstallExtensionFromStore takes the store's newest package of the extension, as the real
// engine fetches it, and installs it as a package file, reporting the id as its path.
func (e *Engine) InstallExtensionFromStore(id string) {
	if e.extensions.hold {
		e.extensions.held = append(e.extensions.held, id)
		return
	}
	file := e.newest(id)
	if file == "" {
		e.extensions.listener.ExtensionInstallDone(engine.InstallResult{Path: id, Error: "the store answered 404"})
		return
	}
	e.installPackage(file, id)
}

// newest is the store's newest package of the extension, or "".
func (e *Engine) newest(id string) string {
	files, _ := filepath.Glob(filepath.Join(e.extensions.store, "crx", id+"_*.crx"))
	if e.extensions.store == "" || len(files) == 0 {
		return ""
	}
	slices.Sort(files)
	return files[len(files)-1]
}

// CheckExtensionUpdates installs the store's newest package of each extension that came from
// it, as the real engine does: one that was off stays off, and one that asks for more than
// was agreed to is turned off. Unlike the real engine it asks about every new permission,
// one Chrome has no warning for too.
func (e *Engine) CheckExtensionUpdates() {
	for _, had := range slices.Clone(e.extensions.list) {
		file := e.newest(had.ID)
		if !e.extensions.fromStore[had.ID] || file == "" {
			continue
		}
		ext, err := readPackage(file)
		if err != nil || ext.Version == had.Version {
			continue
		}
		for _, p := range asked(ext) {
			if !slices.Contains(e.extensions.agreed[ext.ID], p) {
				ext.Asks = append(ext.Asks, p)
			}
		}
		ext.Enabled = had.Enabled && len(ext.Asks) == 0
		e.add(ext)
	}
}

// asked is everything a manifest asks for, its scripts' sites too.
func asked(ext engine.Extension) []string {
	return append(slices.Clone(ext.Permissions), ext.Sites...)
}

// ask asks the app a question about ext.
func (e *Engine) ask(in install, permissions []string) {
	e.extensions.nextID++
	e.extensions.prompts[e.extensions.nextID] = in
	e.extensions.listener.ExtensionInstallPrompt(engine.InstallPrompt{
		ID: e.extensions.nextID, Extension: in.ext.ID, Name: in.ext.Name, Version: in.ext.Version, Icon: in.ext.Icon,
		Permissions: permissions, Update: in.allow, More: in.more != nil, File: !in.store && !in.allow && in.more == nil,
	})
}

// installPackage installs the package file, its end reported with path as its path.
func (e *Engine) installPackage(file, path string) {
	ext, err := readPackage(file)
	if err != nil {
		e.extensions.listener.ExtensionInstallDone(engine.InstallResult{Path: path, Error: err.Error()})
		return
	}
	e.ask(install{path: path, ext: ext, store: path == ext.ID}, asked(ext))
}

func (e *Engine) AnswerInstallPrompt(prompt int64, accept bool) {
	in, ok := e.extensions.prompts[prompt]
	if !ok {
		return
	}
	delete(e.extensions.prompts, prompt)
	if in.more != nil {
		if i := slices.IndexFunc(e.extensions.list, func(x engine.Extension) bool { return x.ID == in.ext.ID }); accept && i >= 0 {
			for _, p := range in.more {
				if x := &e.extensions.list[i]; strings.Contains(p, "://") {
					x.Hosts, x.Sites = append(x.Hosts, p), append(x.Sites, p)
				} else {
					x.Permissions = append(x.Permissions, p)
				}
			}
			e.extensions.listener.ExtensionsChanged()
		}
		return
	}
	if in.allow {
		if accept {
			e.extensions.agreed[in.ext.ID] = asked(in.ext)
			in.ext.Asks, in.ext.Enabled = nil, true
			e.add(in.ext)
		} else {
			e.extensions.listener.ExtensionsChanged()
		}
		return
	}
	if !accept {
		e.extensions.listener.ExtensionInstallDone(engine.InstallResult{Path: in.path, Cancelled: true})
		return
	}
	e.extensions.agreed[in.ext.ID] = asked(in.ext)
	e.extensions.fromStore[in.ext.ID] = in.store
	e.add(in.ext)
	e.extensions.listener.ExtensionInstallDone(engine.InstallResult{Path: in.path, Extension: in.ext.ID})
}

func (e *Engine) LoadUnpackedExtension(dir string) {
	ext, err := readFolder(dir)
	if err != nil {
		e.extensions.listener.ExtensionInstallDone(engine.InstallResult{Path: dir, Error: err.Error()})
		return
	}
	e.add(ext)
	e.extensions.listener.ExtensionInstallDone(engine.InstallResult{Path: dir, Extension: ext.ID})
}

// add installs an extension, in place of an older version of itself.
func (e *Engine) add(ext engine.Extension) {
	ext.Failed = e.extensions.failing[ext.ID]
	e.extensions.list = slices.DeleteFunc(e.extensions.list, func(e engine.Extension) bool { return e.ID == ext.ID })
	e.extensions.list = append(e.extensions.list, ext)
	e.extensions.listener.ExtensionsChanged()
}

func (e *Engine) UninstallExtension(id string) {
	e.extensions.list = slices.DeleteFunc(e.extensions.list, func(e engine.Extension) bool { return e.ID == id })
	e.extensions.listener.ExtensionsChanged()
}

func (e *Engine) SetExtensionEnabled(id string, on bool) {
	for i := range e.extensions.list {
		if e.extensions.list[i].ID == id {
			if ext := e.extensions.list[i]; on && len(ext.Asks) > 0 {
				e.extensions.list[i].MarkedOff = false
				ext.MarkedOff = false
				e.ask(install{ext: ext, allow: true}, ext.Asks)
				return
			}
			e.extensions.list[i].Enabled, e.extensions.list[i].MarkedOff = on, false
			e.extensions.list[i].Failed = on && e.extensions.failing[id]
		}
	}
	e.extensions.listener.ExtensionsChanged()
}

func (e *Engine) SetUserScripts(id string, on bool) {
	for i := range e.extensions.list {
		if x := &e.extensions.list[i]; x.ID == id && x.UserScripts != "" {
			x.UserScripts = map[bool]string{true: "on", false: "off"}[on]
		}
	}
	e.extensions.listener.ExtensionsChanged()
}

// mark takes the store's mark on an extension as the real engine does: a worse one than it had
// turns it off, and one taken back turns it on again when that was all that kept it off.
func (e *Engine) mark(id, mark string) {
	weight := []string{"", "unwanted", "policy", "malware"}
	for i := range e.extensions.list {
		x := &e.extensions.list[i]
		if x.ID != id {
			continue
		}
		worse := slices.Index(weight, mark) > slices.Index(weight, x.Mark)
		x.Mark = mark
		switch {
		case mark == "" && x.MarkedOff:
			x.MarkedOff, x.Enabled = false, len(x.Asks) == 0
		case worse && (x.Enabled || len(x.Asks) > 0):
			x.MarkedOff, x.Enabled = true, false
		}
		x.Failed = x.Enabled && e.extensions.failing[id]
	}
	e.extensions.listener.ExtensionsChanged()
}

func (e *Engine) Extensions() []engine.Extension { return slices.Clone(e.extensions.list) }

// events are the events the real engine can send, as engine/extensions/browser/extensions.cc
// lists them: it stops on any other, and so does the mock.
var events = []string{
	"action.onClicked", "commands.onCommand", "contextMenus.onClicked",
	"notifications.onButtonClicked", "notifications.onClicked", "notifications.onClosed", "notifications.onPermissionLevelChanged",
	"tabs.onActivated", "tabs.onAttached", "tabs.onCreated", "tabs.onDetached", "tabs.onRemoved", "tabs.onUpdated",
	"windows.onBoundsChanged", "windows.onCreated", "windows.onFocusChanged", "windows.onRemoved",
}

func (e *Engine) DispatchExtensionEvent(id, event, args string, _ engine.TabID) {
	if !slices.Contains(events, event) {
		panic("the engine has no event " + event)
	}
	e.extensions.mu.Lock()
	defer e.extensions.mu.Unlock()
	e.extensions.events = append(e.extensions.events, Event{id, event, json.RawMessage(args)})
}

func (e *Engine) PressExtension(id string, tab engine.TabID) {
	i := slices.IndexFunc(e.extensions.list, func(x engine.Extension) bool { return x.ID == id })
	if i >= 0 && slices.Contains(e.extensions.list[i].Permissions, "activeTab") {
		e.extensions.pressed[fmt.Sprint(id, tab)] = e.siteShown(tab)
	}
}

func (e *Engine) SeesPressedTab(id string, tab engine.TabID, u string) bool {
	site := e.extensions.pressed[fmt.Sprint(id, tab)]
	return site != "" && site == e.siteShown(tab) && site == siteOf(u)
}

// siteShown is the scheme and host of the page a tab shows.
func (e *Engine) siteShown(tab engine.TabID) string {
	t := e.tabs[tab]
	if t == nil || t.pos < 0 {
		return ""
	}
	return siteOf(t.history[t.pos])
}

func siteOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (e *Engine) OpenExtensionPopup(w engine.WindowID, id, url string, anchor engine.Rect) {
	e.extensions.mu.Lock()
	e.extensions.popup = &Popup{id, url, anchor}
	e.extensions.popupOver = w
	e.extensions.mu.Unlock()
	e.Feeds(w).Window.Publish(e.WindowState(w))
}

func (e *Engine) CloseExtensionPopup() {
	e.extensions.mu.Lock()
	open, w := e.extensions.popup != nil, e.extensions.popupOver
	e.extensions.popup = nil
	e.extensions.mu.Unlock()
	if open {
		e.Feeds(w).Window.Publish(e.WindowState(w))
		e.extensions.listener.ExtensionPopupClosed()
	}
}

// openPopup is the extension popup the app has open over window w, or nil. Any goroutine.
func (e *Engine) openPopup(w engine.WindowID) any {
	e.extensions.mu.Lock()
	defer e.extensions.mu.Unlock()
	if e.extensions.popup == nil || e.extensions.popupOver != w {
		return nil
	}
	p := *e.extensions.popup
	return p
}

// ChoosePath answers with what the test said the user would pick.
func (e *Engine) ChoosePath(engine.WindowID, engine.PathKind) {
	e.extensions.mu.Lock()
	path := e.extensions.choose
	e.extensions.choose = ""
	e.extensions.mu.Unlock()
	e.extensions.listener.PathChosen(path)
}

// Call calls one of the browser's APIs as code in an extension would, from a tab's page
// or, with tab zero, from its popup or background script, and returns the app's answer.
// Any goroutine but the main thread.
func (e *Engine) Call(extension, name, args string, tab engine.TabID) Answer {
	answer := make(chan Answer, 1)
	e.Post(func() {
		result, err := e.extensions.listener.ExtensionCall(engine.ExtensionCall{Extension: extension, Name: name, Args: args, Tab: tab})
		answer <- Answer{Result: json.RawMessage(result), Error: err}
	})
	return <-answer
}

// FireExtension makes the runtime do what happens outside the app. Any goroutine.
//
//	choose      the next ChoosePath picks value
//	load        the extension in the folder value is loaded unpacked, as Load unpacked does
//	install     extension's page in the store asks to install it
//	refuse      the install extension's page in the store began fails, for the reason value
//	update      the time to check for updates has come
//	closePopup  the user clicked outside the popup
//	more        extension asks for more itself: value is a JSON list of permissions and sites
//	mark        the store's answer marks extension as value, or takes its mark back
//	blocked     extension's rules have blocked value requests in the tab window 1 shows
func (e *Engine) FireExtension(kind, extension, value string) {
	switch kind {
	case "choose":
		e.extensions.mu.Lock()
		e.extensions.choose = value
		e.extensions.mu.Unlock()
	case "load":
		e.Post(func() { e.LoadUnpackedExtension(value) })
	case "install":
		e.Post(func() { e.InstallExtensionFromStore(extension) })
	case "refuse":
		e.Post(func() {
			e.extensions.listener.ExtensionInstallDone(engine.InstallResult{Extension: extension, Error: value})
		})
	case "update":
		e.Post(e.CheckExtensionUpdates)
	case "failed": // Its background can't start, for value 1, now and as it is added; else it can.
		e.extensions.failing[extension] = value == "1"
		for i := range e.extensions.list {
			if e.extensions.list[i].ID == extension {
				e.extensions.list[i].Failed = value == "1"
			}
		}
		e.extensions.listener.ExtensionsChanged()
	case "panel": // It adds a panel to the developer tools, for value 1.
		for i := range e.extensions.list {
			if e.extensions.list[i].ID == extension {
				e.extensions.list[i].DevtoolsPanel = value == "1"
			}
		}
		e.extensions.listener.ExtensionsChanged()
	case "id": // It is the store's extension with the id value from now on: some are known by their ids.
		for i := range e.extensions.list {
			if e.extensions.list[i].ID == extension {
				e.extensions.list[i].ID = value
			}
		}
		e.extensions.listener.ExtensionsChanged()
	case "more": // It asks for the JSON list value, as chrome.permissions.request does.
		e.Post(func() {
			for _, x := range e.extensions.list {
				if x.ID == extension {
					in := install{ext: x}
					json.Unmarshal([]byte(value), &in.more)
					e.ask(in, in.more)
				}
			}
		})
	case "mark": // The store marks it as value: "malware", "policy", "unwanted", or "" to take it back.
		e.Post(func() { e.mark(extension, value) })
	case "closePopup":
		e.Post(e.CloseExtensionPopup)
	case "blocked":
		e.Post(func() {
			var n int
			fmt.Sscan(value, &n)
			e.extensions.listener.ExtensionBlockedCount(extension, e.shown(1, 0), n)
		})
	}
}

// State is what a test reads back: the events fired so far and the open popup.
type State struct {
	Events []Event `json:"events"`
	Popup  *Popup  `json:"popup"`
}

// ExtensionState returns the events fired so far and the open popup. Any goroutine.
func (e *Engine) ExtensionState() State {
	e.extensions.mu.Lock()
	defer e.extensions.mu.Unlock()
	return State{Events: slices.Clone(e.extensions.events), Popup: e.extensions.popup}
}

// readPackage reads a CRX3 file: "Cr24", 3, the header's length, the header, a zip. The
// id is in the header's signed data.
func readPackage(path string) (engine.Extension, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return engine.Extension{}, err
	}
	if len(data) < 12 || string(data[:4]) != "Cr24" || binary.LittleEndian.Uint32(data[4:]) != 3 {
		return engine.Extension{}, errors.New("not a CRX3 package")
	}
	header := data[12 : 12+binary.LittleEndian.Uint32(data[8:])]
	archive := data[12+len(header):]
	// Field 10000 of the header is the signed data, whose field 1 is the id's 16 bytes.
	id := field(field(header, 10000), 1)
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return engine.Extension{}, err
	}
	ext, err := read(z, letters(id))
	ext.Path = path
	return ext, err
}

// readFolder reads an unpacked extension. Its id is its folder's path, hashed.
func readFolder(dir string) (engine.Extension, error) {
	sum := sha256.Sum256([]byte(dir))
	ext, err := read(os.DirFS(dir), letters(sum[:16]))
	ext.Path, ext.Unpacked = dir, true
	return ext, err
}

// letters is an extension id: each half byte as a letter from a to p.
func letters(b []byte) string {
	var s strings.Builder
	for _, c := range b {
		s.WriteByte('a' + c>>4)
		s.WriteByte('a' + c&15)
	}
	return s.String()
}

// field returns the first length-delimited protobuf field with this number.
func field(msg []byte, number uint64) []byte {
	for len(msg) > 0 {
		key, n := binary.Uvarint(msg)
		msg = msg[n:]
		size, n := binary.Uvarint(msg)
		msg = msg[n:]
		if key>>3 == number {
			return msg[:size]
		}
		msg = msg[size:]
	}
	return nil
}

// manifest is the part of manifest.json the browser shows or acts on.
type manifest struct {
	Name          string            `json:"name"`
	Version       string            `json:"version"`
	Description   string            `json:"description"`
	DefaultLocale string            `json:"default_locale"`
	Icons         map[string]string `json:"icons"`
	Permissions   []string          `json:"permissions"`
	Hosts         []string          `json:"host_permissions"`
	Scripts       []struct {
		Matches []string `json:"matches"`
	} `json:"content_scripts"`
	OptionsPage  string `json:"options_page"`
	DevtoolsPage string `json:"devtools_page"`
	Action       *struct {
		Title string `json:"default_title"`
		Popup string `json:"default_popup"`
		Icon  any    `json:"default_icon"`
	} `json:"action"`
	Commands map[string]struct {
		Description string `json:"description"`
	} `json:"commands"`
}

func read(files fs.FS, id string) (engine.Extension, error) {
	raw, err := fs.ReadFile(files, "manifest.json")
	if err != nil {
		return engine.Extension{}, err
	}
	var m manifest
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &m); err != nil {
		return engine.Extension{}, fmt.Errorf("manifest.json: %v", err)
	}
	text := func(s string) string { return message(files, m.DefaultLocale, s) }
	// A page inside the extension, as the URL the engine serves it at.
	page := func(path string) string {
		if path == "" {
			return ""
		}
		return "chrome-extension://" + id + "/" + strings.TrimPrefix(path, "/")
	}
	ext := engine.Extension{
		ID: id, Name: text(m.Name), Version: m.Version, Description: text(m.Description), Enabled: true,
		Icon: image(files, biggest(m.Icons)), Permissions: m.Permissions, Hosts: m.Hosts,
		OptionsPage: page(m.OptionsPage), DevtoolsPanel: m.DevtoolsPage != "",
	}
	if slices.Contains(m.Permissions, "userScripts") {
		ext.UserScripts = "off"
	}
	sites := slices.Clone(m.Hosts)
	for _, s := range m.Scripts {
		sites = append(sites, s.Matches...)
	}
	slices.Sort(sites)
	ext.Sites = slices.Compact(sites)
	if a := m.Action; a != nil {
		ext.HasAction, ext.ActionTitle, ext.ActionPopup = true, text(a.Title), page(a.Popup)
		switch icon := a.Icon.(type) {
		case string:
			ext.ActionIcon = image(files, icon)
		case map[string]any:
			bySize := map[string]string{}
			for size, path := range icon {
				bySize[size], _ = path.(string)
			}
			ext.ActionIcon = image(files, biggest(bySize))
		}
	}
	for name, c := range m.Commands {
		ext.Commands = append(ext.Commands, engine.ExtensionCommand{Name: name, Description: text(c.Description)})
	}
	slices.SortFunc(ext.Commands, func(a, b engine.ExtensionCommand) int { return strings.Compare(a.Name, b.Name) })
	return ext, nil
}

// biggest is the path of the largest icon in a manifest's size-to-path table.
func biggest(bySize map[string]string) string {
	best, path := 0, ""
	for size, p := range bySize {
		var n int
		fmt.Sscan(size, &n)
		if n > best {
			best, path = n, p
		}
	}
	return path
}

// image reads a PNG from the package into a data: URL.
func image(files fs.FS, path string) string {
	if path == "" {
		return ""
	}
	f, err := files.Open(strings.TrimPrefix(path, "/"))
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
}

// message looks "__MSG_name__" up in the package's default locale. Names aren't case
// sensitive.
func message(files fs.FS, locale, s string) string {
	if !strings.HasPrefix(s, "__MSG_") || !strings.HasSuffix(s, "__") {
		return s
	}
	raw, err := fs.ReadFile(files, filepath.ToSlash(filepath.Join("_locales", locale, "messages.json")))
	if err != nil {
		return s
	}
	var messages map[string]struct {
		Message string `json:"message"`
	}
	json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &messages)
	for name, m := range messages {
		if strings.EqualFold(name, s[6:len(s)-2]) {
			return m.Message
		}
	}
	return s
}
