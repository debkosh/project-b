//go:build extensions

// Package extensions owns what the browser decides about extensions: the answer to an
// install's question, which buttons are pinned to the toolbar, and what each button shows.
// The engine runs the extensions and remembers which are installed; this package asks it.
package extensions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"projectb/engine"
	"projectb/timeline"
)

// saved is what this package keeps in the profile, in extensions.json.
type saved struct {
	Pinned []string `json:"pinned"`
	// KeptOff is what the person said no to of an extension's update, by its id.
	KeptOff map[string][]string `json:"keptOff,omitempty"`
	// ToldMark is the store's mark on an extension whose question opened by itself, by its id.
	ToldMark map[string]string `json:"toldMark,omitempty"`
	// Silent is the extensions whose notifications the person turned off.
	Silent []string `json:"silent,omitempty"`
}

// Button is one extension's toolbar button as a tab shows it.
type Button struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Title          string `json:"title"`
	Icon           string `json:"icon"`
	Badge          string `json:"badge"`
	BadgeColor     string `json:"badgeColor"`
	BadgeTextColor string `json:"badgeTextColor"`
	Enabled        bool   `json:"enabled"`
	Pinned         bool   `json:"pinned"`
}

// Question is the engine's question as the shell shows it: Can is what its permissions let the
// extension do, in words.
type Question struct {
	engine.InstallPrompt
	Can []Can `json:"can"`
	// Number tells this question from those before and after it: an answer names it.
	Number int `json:"number"`
	// own is a removal the app asks about, which no engine waits for an answer to.
	own bool
}

// Row is an installed extension as settings shows it, Can as in Question.
type Row struct {
	engine.Extension
	Can []Can `json:"can"`
	// ScriptsOff is a script manager whose scripts the person hasn't allowed, which the row says.
	ScriptsOff bool `json:"scriptsOff"`
	// Panel is "only" for one whose whole job is a panel in the developer tools, which don't show it,
	// "too" for one that adds one beside its job, and "" for any other.
	Panel string `json:"panel"`
	// Notifications is "on" or "off" for one that asks to show them, and "" for any other.
	Notifications string `json:"notifications"`
	// NeedsApp is one that leans on an app on this computer, which it can't reach yet.
	NeedsApp bool `json:"needsApp"`
}

// scriptManagers are the extensions whose whole job is the person's scripts, by their ids in the
// store: until user scripts are allowed they do nothing, so their row says it, and the shell once,
// right after one is added. What an extension asks for doesn't tell: uBlock Origin Lite has user
// scripts for custom filters alone, and nobody is to be led to allow them for nothing. Only ones
// tried in the real app are here; one that isn't still has the switch in its details.
var scriptManagers = map[string]bool{
	"dhdgffkkebhmkfjojejmpbldmpobfkfo": true, // Tampermonkey 5.5.1, 2026-12-25.
}

func scriptsOff(e engine.Extension) bool { return e.UserScripts == "off" && scriptManagers[e.ID] }

// panelsOnly are the extensions whose whole job is a panel in the developer tools, by their ids in
// the store: nothing else tells them from one that adds a panel beside its job, as Adblock Plus does.
// As with scriptManagers, only ones tried in the real app are here.
var panelsOnly = map[string]bool{
	"fmkadmapgofadopljbjfkapdkoienihi": true, // React Developer Tools 8.0.1, 2026-12-25.
}

func panel(e engine.Extension) string {
	switch {
	case !e.DevtoolsPanel:
		return ""
	case panelsOnly[e.ID]:
		return "only"
	}
	return "too"
}

// haveApps are the extensions that lean on an app of theirs on this computer, by their ids in the store.
// Chrome lets them talk to it by native messaging, which we don't have: they start and look fine, and
// a password manager that looks fine is trusted. The permission alone doesn't tell, as others have it
// for something beside their job. As with scriptManagers, only ones tried in the real app are here.
var haveApps = map[string]bool{
	"aeblfdkhhhdcdjpifhhbdiojplfjncoa": true, // 1Password 8.12.50.20, 2026-12-25.
}

// needsApp is Row's: one that is off does nothing, and its row says that alone.
func needsApp(e engine.Extension) bool { return e.Enabled && haveApps[e.ID] }

// View is everything the extension manager in settings shows.
type View struct {
	Installed []Row    `json:"installed"`
	Pinned    []string `json:"pinned"`
	// Error is why the last install or load failed, until the next one starts.
	Error string `json:"error"`
}

// Manager owns the pins, the buttons and the install waiting for an answer.
type Manager struct {
	eng  engine.Extensions
	path string

	saved   saved
	list    []engine.Extension
	actions map[string]*action

	prompt *Question
	// over is the tab in front when prompt came: the page that asked, or Settings.
	over engine.TabID
	// accepted is the last install said yes to, which refused names when it then fails.
	accepted engine.InstallPrompt
	refused  *Refused
	// added is when the accepted install came in, zero once partly has been said of it.
	added    time.Time
	partly   *Partly
	marked   *Marked
	failure  string
	choosing engine.PathKind
	// popup is the extension whose popup is open, or "".
	popup string

	// asked is how many questions there have been.
	asked int

	activeTab func() engine.TabID
	onChanged []func()
	onClicked func(id string, tab engine.TabID)
	// onNotifying hears that the person turned an extension's notifications on or off.
	onNotifying func(id string, on bool)

	// queue is the extensions an import installs from the store, one at a time, the
	// first being installed; each ends with done.
	queue []storeInstall

	// updates is the wait for the next check for newer versions.
	updates *time.Timer
}

// UpdateEvery is how often the store is asked for newer versions, as often as Chrome asks.
const UpdateEvery = 5 * time.Hour

// StartUpdates asks the engine to bring what came from the store up to date, now and then
// every UpdateEvery; app.Start asks for it through later.Run, after the start-up wait. post
// runs a function on the main thread.
func (m *Manager) StartUpdates(post func(func())) {
	m.eng.CheckExtensionUpdates()
	m.updates = time.AfterFunc(UpdateEvery, func() { post(func() { m.StartUpdates(post) }) })
}

// Refused is an extension a store's page began to install that wasn't: the shell says so
// until the person has read it.
type Refused struct {
	Name string `json:"name"`
	Icon string `json:"icon"`
	Why  string `json:"why"`
}

// Partly is an extension just added that doesn't do its job yet: its background couldn't start, or,
// with ScriptsOff, it's a script manager whose scripts aren't allowed, or, with PanelOnly, all it does
// is a panel our developer tools don't show, or it needs an app it can't reach. The shell says so once, as
// that's when a person decides whether to rely on it. Settings' row says it from then on.
type Partly struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ScriptsOff bool   `json:"scriptsOff"`
	PanelOnly  bool   `json:"panelOnly"`
}

// partlyWithin is how soon after it came in an extension has to fail for the shell to say so.
const partlyWithin = 5 * time.Second

// storeInstall is an extension an import asked for, and what to call when it ends.
type storeInstall struct {
	id   string
	done func(engine.InstallResult)
}

// New returns a manager with what the profile in dir saved. activeTab says which tab
// is showing.
func New(eng engine.Extensions, dir string, activeTab func() engine.TabID) *Manager {
	m := &Manager{
		eng: eng, path: filepath.Join(dir, "extensions.json"),
		actions: map[string]*action{}, activeTab: activeTab,
	}
	if b, err := os.ReadFile(m.path); err == nil {
		if err := json.Unmarshal(b, &m.saved); err != nil {
			timeline.Errorf("extensions: %s: %v", m.path, err)
		}
	}
	m.list = eng.Extensions()
	return m
}

// OnChanged subscribes to any change in what the shell or the settings page shows.
func (m *Manager) OnChanged(f func()) { m.onChanged = append(m.onChanged, f) }

// OnClicked subscribes to a click on a button that has no popup to open.
func (m *Manager) OnClicked(f func(id string, tab engine.TabID)) { m.onClicked = f }

func (m *Manager) changed() {
	for _, f := range m.onChanged {
		f()
	}
}

func (m *Manager) save() {
	b, _ := json.Marshal(m.saved)
	if err := os.WriteFile(m.path, append(b, '\n'), 0o600); err != nil {
		timeline.Errorf("extensions: %v", err)
	}
}

// Installed returns what the engine has installed.
func (m *Manager) Installed() []engine.Extension { return m.list }

// Get returns one installed extension.
func (m *Manager) Get(id string) (engine.Extension, bool) {
	for _, e := range m.list {
		if e.ID == id {
			return e, true
		}
	}
	return engine.Extension{}, false
}

// View returns what the extension manager in settings shows.
func (m *Manager) View() View {
	// Lists go to the page as lists, never null.
	rows := []Row{}
	for _, e := range m.list {
		rows = append(rows, Row{e, Words(slices.Concat(e.Permissions, e.Sites), false), scriptsOff(e), panel(e), m.notifications(e), needsApp(e)})
	}
	return View{
		Installed: rows,
		Pinned:    append([]string{}, m.saved.Pinned...),
		Error:     m.failure,
	}
}

// HandleChanged takes the engine's list again, and forgets the pins and button state of
// extensions that are gone.
func (m *Manager) HandleChanged() {
	has := func(id string) bool { _, ok := m.Get(id); return ok }
	had := has(m.accepted.Extension)
	m.list = m.eng.Extensions()
	if e, ok := m.Get(m.accepted.Extension); ok {
		if !had {
			m.added = time.Now()
		}
		failed := e.Failed && time.Since(m.added) < partlyWithin
		if failed {
			m.added = time.Time{}
		}
		// Whoever has gone on to another page isn't stopped there.
		if (failed || !had && (scriptsOff(e) || panel(e) == "only" || needsApp(e))) && m.over == m.activeTab() {
			m.partly = &Partly{e.ID, e.Name, !failed && scriptsOff(e), !failed && panel(e) == "only"}
		}
	}
	if kept := slices.DeleteFunc(slices.Clone(m.saved.Pinned), func(id string) bool { return !has(id) }); len(kept) != len(m.saved.Pinned) {
		m.saved.Pinned = kept
		m.save()
	}
	if kept := slices.DeleteFunc(slices.Clone(m.saved.Silent), func(id string) bool { return !has(id) }); len(kept) != len(m.saved.Silent) {
		m.saved.Silent = kept
		m.save()
	}
	for id := range m.saved.KeptOff {
		if e, _ := m.Get(id); len(e.Asks) == 0 {
			delete(m.saved.KeptOff, id)
			m.save()
		}
	}
	m.marksChanged()
	for id := range m.actions {
		if !has(id) {
			delete(m.actions, id)
		}
	}
	m.changed()
}

// Waiting is an extension that is off until the person allows what its update asks for.
type Waiting struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
	// Mark is the store's, when that is why it is off.
	Mark string `json:"mark"`
	// Answered says the person has said no to all of it, so nothing calls them to it again.
	Answered bool `json:"answered"`
}

// Asking returns the extensions that are off for the store's mark, and those whose update waits
// for the person's answer.
func (m *Manager) Asking() []Waiting {
	out := []Waiting{}
	for _, e := range m.list {
		if isOffMarked(e) {
			out = append(out, Waiting{e.ID, e.Name, e.Icon, e.Mark, !e.MarkedOff})
		} else if len(e.Asks) > 0 {
			out = append(out, Waiting{e.ID, e.Name, e.Icon, "", !slices.ContainsFunc(e.Asks, func(p string) bool {
				return !slices.Contains(m.saved.KeptOff[e.ID], p)
			})})
		}
	}
	return out
}

// Remove uninstalls an extension.
func (m *Manager) Remove(id string) { m.eng.UninstallExtension(id) }

// SetEnabled turns an extension on or off, as its switch in Settings asks. Turning on one whose
// update asks for more than the person agreed to asks them first, through HandlePrompt, and one
// the store has marked, through Marked.
func (m *Manager) SetEnabled(id string, on bool) {
	if e, _ := m.Get(id); on && isOffMarked(e) {
		m.askMarked(e, true)
		return
	}
	m.eng.SetExtensionEnabled(id, on)
}

// SetUserScripts lets an extension run the scripts the person gives it, or no longer, as its switch
// in Settings asks.
func (m *Manager) SetUserScripts(id string, on bool) { m.eng.SetUserScripts(id, on) }

// notifications is Row's: they are on from the start, as the question before adding one says it
// can show them, and the switch in its details turns them off.
func (m *Manager) notifications(e engine.Extension) string {
	switch {
	case !slices.Contains(e.Permissions, "notifications"):
		return ""
	case slices.Contains(m.saved.Silent, e.ID):
		return "off"
	}
	return "on"
}

// Notifies says whether an extension may show notifications now.
func (m *Manager) Notifies(id string) bool {
	e, _ := m.Get(id)
	return e.Enabled && m.notifications(e) == "on"
}

// OnNotifying has f hear of an extension whose notifications the person turned on or off.
func (m *Manager) OnNotifying(f func(id string, on bool)) { m.onNotifying = f }

// SetNotifications lets an extension show notifications, or no longer, as its switch in Settings
// asks.
func (m *Manager) SetNotifications(id string, on bool) {
	e, _ := m.Get(id)
	if is := m.notifications(e); is == "" || on == (is == "on") {
		return
	}
	if on {
		m.saved.Silent = slices.DeleteFunc(m.saved.Silent, func(s string) bool { return s == id })
	} else {
		m.saved.Silent = append(m.saved.Silent, id)
	}
	m.save()
	m.changed()
	m.onNotifying(id, on)
}

// Allow opens the question of an extension in Asking, from the Extensions menu.
func (m *Manager) Allow(id string) {
	if e, _ := m.Get(id); isOffMarked(e) {
		// The way past the store's word that one is harmful is in Settings alone.
		m.askMarked(e, e.Mark != harmful)
		return
	}
	m.eng.SetExtensionEnabled(id, true)
}

// Pinned says whether an extension's button is on the toolbar.
func (m *Manager) Pinned(id string) bool { return slices.Contains(m.saved.Pinned, id) }

// Pin puts an extension's button on the toolbar, after the ones already there, or takes
// it off.
func (m *Manager) Pin(id string, on bool) {
	if _, ok := m.Get(id); !ok || on == m.Pinned(id) {
		return
	}
	if on {
		m.saved.Pinned = append(m.saved.Pinned, id)
	} else {
		m.saved.Pinned = slices.DeleteFunc(m.saved.Pinned, func(p string) bool { return p == id })
	}
	m.save()
	m.changed()
}

// LoadUnpacked asks the user, on window w, for a folder and loads the extension in it.
func (m *Manager) LoadUnpacked(w engine.WindowID) {
	m.choosing = engine.PathFolder
	m.eng.ChoosePath(w, engine.PathFolder)
}

// InstallPackage asks the user, on window w, for a package file and installs it.
func (m *Manager) InstallPackage(w engine.WindowID) {
	m.choosing = engine.PathPackage
	m.eng.ChoosePath(w, engine.PathPackage)
}

// HandlePathChosen takes the folder or package the user picked.
func (m *Manager) HandlePathChosen(path string) {
	kind := m.choosing
	m.choosing = 0
	if path == "" {
		return
	}
	m.failure = ""
	if kind == engine.PathFolder {
		m.eng.LoadUnpackedExtension(path)
	} else {
		m.eng.InstallExtension(path)
	}
	m.changed()
}

// Prompt is the install waiting for the user's answer, or nil.
func (m *Manager) Prompt() *Question { return m.prompt }

// HandlePrompt shows the engine's question, in the shell, over the window. An install an
// import asked for was answered when the person ticked Extensions, so it goes on.
func (m *Manager) HandlePrompt(p engine.InstallPrompt) {
	if len(m.queue) > 0 && m.queue[0].id == p.Extension && !p.More {
		m.eng.AnswerInstallPrompt(p.ID, true)
		return
	}
	// An extension can ask at any moment, so it never takes the place of a question the person may
	// be pressing a button of.
	if p.More && m.prompt != nil {
		m.eng.AnswerInstallPrompt(p.ID, false)
		return
	}
	if p.More {
		m.eng.CloseExtensionPopup() // It would cover the question, which it asked.
	}
	m.show(Question{InstallPrompt: p, Can: Words(p.Permissions, p.Update || p.More)})
}

// show puts a question over the window. One it takes the place of is closed first, with no answer,
// so whoever asked it isn't left waiting.
func (m *Manager) show(q Question) {
	if m.prompt != nil {
		m.DismissPrompt()
	}
	m.asked++
	q.Number = m.asked
	m.prompt, m.over = &q, m.activeTab()
	m.changed()
}

// Answer is the person's answer to the question of that number, which the shell showed. It is for
// that one alone: the question open by now may be another.
func (m *Manager) Answer(number int, accept bool) {
	if m.prompt != nil && m.prompt.Number == number {
		m.AnswerPrompt(accept)
	}
}

// InstallFromStore installs the extension id from the store, once those asked for before
// it have ended, with no prompt: the person asked for it by bringing it over from another
// browser, which had it. done says how it ended.
func (m *Manager) InstallFromStore(id string, done func(engine.InstallResult)) {
	m.queue = append(m.queue, storeInstall{id, done})
	if len(m.queue) == 1 {
		m.eng.InstallExtensionFromStore(id)
	}
}

// DropFromStore drops installs of ids an import asked for that haven't started; one
// installing ends as it would, and its done is still called.
func (m *Manager) DropFromStore(ids []string) {
	if len(m.queue) < 2 {
		return
	}
	rest := slices.DeleteFunc(m.queue[1:], func(s storeInstall) bool { return slices.Contains(ids, s.id) })
	m.queue = append(m.queue[:1], rest...)
}

// AnswerPrompt gives the engine the user's answer.
func (m *Manager) AnswerPrompt(accept bool) {
	if m.prompt == nil {
		return
	}
	p := m.prompt
	if p.own {
		m.prompt = nil
		if accept {
			m.Remove(p.Extension)
		}
		m.changed()
		return
	}
	if accept && !p.Update && !p.Remove && !p.More {
		m.accepted = p.InstallPrompt
	}
	if p.Update && !accept {
		if m.saved.KeptOff == nil {
			m.saved.KeptOff = map[string][]string{}
		}
		m.saved.KeptOff[p.Extension] = p.Permissions
		m.save()
	}
	m.closePrompt(accept)
}

// DismissPrompt closes the question with no answer, as Escape does. The engine takes it as a
// no; an update's question still waits for the person.
func (m *Manager) DismissPrompt() {
	if m.prompt != nil && m.prompt.own {
		m.AnswerPrompt(false)
	} else if m.prompt != nil {
		m.closePrompt(false)
	}
}

func (m *Manager) closePrompt(accept bool) {
	id := m.prompt.ID
	m.prompt = nil
	m.eng.AnswerInstallPrompt(id, accept)
	m.changed()
}

// HandleTabClosed closes the question asked over a tab that closed, as Escape does.
func (m *Manager) HandleTabClosed(id engine.TabID) {
	if m.prompt != nil && m.over == id {
		m.DismissPrompt()
	}
}

// DismissError forgets why the last install or load failed, once the user has read it.
func (m *Manager) DismissError() {
	if m.failure == "" {
		return
	}
	m.failure = ""
	m.changed()
}

// Refused is the store page's install that failed, or nil.
func (m *Manager) Refused() *Refused { return m.refused }

// DismissRefused forgets it, once the person has read it.
func (m *Manager) DismissRefused() {
	m.refused = nil
	m.changed()
}

// Partly is the extension just added that doesn't fully work, or nil.
func (m *Manager) Partly() *Partly { return m.partly }

// DismissPartly forgets it, once the person has read it.
func (m *Manager) DismissPartly() {
	m.partly = nil
	m.changed()
}

// HandleInstallDone keeps the reason when an install or a load failed. An import's
// install tells the import instead, and the next one starts.
func (m *Manager) HandleInstallDone(r engine.InstallResult) {
	if len(m.queue) > 0 && m.queue[0].id == r.Path {
		done := m.queue[0].done
		m.queue = m.queue[1:]
		if len(m.queue) > 0 {
			m.eng.InstallExtensionFromStore(m.queue[0].id)
		}
		done(r)
		return
	}
	if r.Path == "" {
		m.refused = &Refused{Name: r.Extension, Why: r.Error}
		if m.accepted.Extension == r.Extension {
			m.refused.Name, m.refused.Icon = m.accepted.Name, m.accepted.Icon
		}
		m.changed()
		return
	}
	m.failure = r.Error
	m.changed()
}
