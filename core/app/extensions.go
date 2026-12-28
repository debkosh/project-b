//go:build extensions

package app

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"projectb/engine"
	"projectb/extensions"
	"projectb/extensions/chromeapi"
	"projectb/flags"
	"projectb/links"
	"projectb/settings"
	"projectb/shell"
	"projectb/tabs"
)

func init() { starters = append(starters, startExtensions) }

// extensionManagers is each app's extension manager, for the tests.
var extensionManagers = map[*App]*extensions.Manager{}

// Extensions returns the app's extension manager.
func (a *App) Extensions() *extensions.Manager { return extensionManagers[a] }

// startExtensions builds the extension manager and Chrome's API on Go's tabs, and wires
// them: the engine's extension events in, the shell's buttons and the settings page's
// extension manager out. While the Extensions flag is on, as it is by default: off, the build carries
// the code and nothing of it runs.
func startExtensions(a *App, e engine.Engine, cfg Config) {
	if !a.Flags.IsOn(flags.Extensions) {
		return
	}
	eng := e.(engine.Extensions)
	m := extensions.New(eng, cfg.ProfileDir, a.Tabs.ActiveID)
	api := chromeapi.New(eng, a.Tabs, a.Window, a, m)
	api.SetDownloader(extensionDownloads{a})
	api.SetLanguageOf(func(tab engine.TabID) string { return a.translator.languages[tab] })
	api.KeepMenus(cfg.ProfileDir, e.Post)
	m.OnChanged(api.DropMenus)
	api.SetNotifier(a.System)
	m.OnChanged(api.NotesChanged)
	m.OnNotifying(api.NotifyingChanged)
	a.onExtensionNote = api.NoteClicked
	a.onStop = api.WriteMenus
	a.menus.extensions = func(t tabs.Tab, cm engine.ContextMenu) []menuAction {
		return extensionActions(api.MenuRows(t, cm))
	}
	a.menus.runExtension = func(tab engine.TabID, cm engine.ContextMenu, id string) {
		ext, item, _ := strings.Cut(strings.TrimPrefix(id, "extension."), ".")
		api.MenuChosen(ext, item, tab, cm)
	}
	extensionManagers[a] = m
	eng.SetExtensionsListener(&extensionEvents{m, api})

	m.OnClicked(api.Clicked)
	a.Tabs.OnListChanged(api.TabsChanged)
	a.Tabs.OnChanged(api.TabChanged)
	a.Tabs.OnClosed(func(t tabs.Tab) { m.HandleTabClosed(t.ID) })
	a.Window.OnEvent(api.WindowEvent)

	// The shell draws the buttons; they differ by tab, so they go again when the active
	// tab changes.
	buttons := func() map[string]any {
		return map[string]any{"installed": len(m.Installed()), "buttons": m.Buttons(), "asking": m.Asking(), "popup": m.OpenPopup(), "prompt": m.Prompt(), "refused": m.Refused(), "partly": m.Partly(), "marked": m.Marked()}
	}
	sendButtons := func() { a.Shell.Send(map[string]any{"t": "extensions", "extensions": buttons()}) }
	m.OnChanged(sendButtons)
	a.Tabs.OnListChanged(sendButtons)
	// Another tab in front, or a new page in it, is a good moment to be asked something, as is
	// coming back to the window. A new tab isn't: a person types there at once. Nor is a move
	// within a page: a search field makes one with each letter.
	a.onWindowFocused = m.HandleGoodMoment
	shown := a.Tabs.Active().ID
	a.Tabs.OnListChanged(func() {
		if t := a.Tabs.Active(); t.ID != shown {
			if shown = t.ID; t.URL != "" {
				m.HandleGoodMoment()
			}
		}
	})
	a.Tabs.OnNavigationFinished(func(t tabs.Tab) {
		if t.ID == a.Tabs.Active().ID && t.URL != "" && t.NewPage {
			m.HandleGoodMoment()
		}
	})
	waiting := false
	m.OnChanged(func() {
		if waiting || !m.HasHarmfulToTell() {
			return
		}
		waiting = true
		time.AfterFunc(harmfulPatience, func() { e.Post(func() { waiting = false; m.HandleGoodMoment() }) })
	})
	a.Shell.AddPart(extensionsShellPart(a, m, buttons))

	m.OnChanged(func() { a.Settings.Send(map[string]any{"t": "extensions", "extensions": m.View()}) })
	a.imports.store = importStore{m}
	a.Settings.AddPart(extensionsSettingsPart(a, m))
	a.onBegun = func() { m.StartUpdates(e.Post) }
}

// extensionActions are the extensions' rows of a page's menu. A menu opens one submenu, so what
// an extension puts deeper is in it too, named with the item it is under.
func extensionActions(rows []chromeapi.ExtensionRow) []menuAction {
	var out []menuAction
	for _, r := range rows {
		action := func(row chromeapi.MenuRow, title string, enabled bool) menuAction {
			a := menuAction{ID: "extension." + r.Extension.ID + "." + row.ID, Title: title, Group: "extension", Enabled: enabled, Checked: row.Checked}
			if row.Type != "normal" {
				a.Type = row.Type
			}
			return a
		}
		var under func(rows []chromeapi.MenuRow, before string, enabled bool) []menuAction
		under = func(rows []chromeapi.MenuRow, before string, enabled bool) []menuAction {
			var out []menuAction
			for _, row := range rows {
				if row.Rows != nil {
					out = append(out, under(row.Rows, before+row.Title+" › ", enabled && row.Enabled)...)
				} else {
					out = append(out, action(row, before+row.Title, enabled && row.Enabled))
				}
			}
			return out
		}
		top := action(r.MenuRow, r.Title, r.Enabled)
		top.Icon, top.From = r.Extension.Icon, r.Extension.Name
		top.Actions = under(r.Rows, "", true)
		out = append(out, top)
	}
	return out
}

// harmfulPatience is how long the question about an extension the store took down as harmful
// waits for a good moment before it opens all the same.
const harmfulPatience = 10 * time.Minute

// extensionDownloads starts an extension's download (chrome.downloads.download) in the
// app's own downloads, where policy allows its address.
type extensionDownloads struct{ a *App }

func (d extensionDownloads) Download(address, name string, saveAs bool, conflict string) (int, error) {
	if !d.a.Policy.IsAllowedURL(address) {
		return 0, errors.New("This address is blocked")
	}
	return d.a.Downloads.Download(address, name, saveAs, conflict), nil
}

// extensionEvents is the engine's extension listener: each function only forwards.
type extensionEvents struct {
	m   *extensions.Manager
	api *chromeapi.API
}

func (x *extensionEvents) ExtensionsChanged()                            { x.m.HandleChanged() }
func (x *extensionEvents) ExtensionInstallPrompt(p engine.InstallPrompt) { x.m.HandlePrompt(p) }
func (x *extensionEvents) ExtensionInstallDone(r engine.InstallResult)   { x.m.HandleInstallDone(r) }
func (x *extensionEvents) ExtensionCall(c engine.ExtensionCall) (string, string) {
	return x.api.Call(c)
}
func (x *extensionEvents) ExtensionPopupClosed()  { x.m.HandlePopupClosed() }
func (x *extensionEvents) PathChosen(path string) { x.m.HandlePathChosen(path) }
func (x *extensionEvents) ExtensionBlockedCount(id string, tab engine.TabID, count int) {
	x.m.HandleBlockedCount(id, tab, count)
}

// extensionCommand is what the shell and the settings page send about extensions.
type extensionCommand struct {
	ID   string      `json:"extension"`
	Text string      `json:"text"`
	On   bool        `json:"on"`
	Rect engine.Rect `json:"rect"`
	// Question is the number of the question an answer is to.
	Question int `json:"question"`
}

// The shell's part: the buttons and the install prompt in its snapshot, and a press on a
// button, a pin, the prompt's answer, and the menu's way to the extension manager.
func extensionsShellPart(a *App, m *extensions.Manager, buttons func() map[string]any) shell.Part {
	return shell.Part{
		Snapshot: func(into map[string]any) { into["extensions"] = buttons() },
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			var c extensionCommand
			json.Unmarshal(msg, &c)
			switch t {
			case "extensionClick":
				m.Click(w, a.Tabs.ActiveIn(w), c.ID, c.Rect)
			case "extensionAnswerPrompt":
				m.Answer(c.Question, c.On)
			case "extensionDismissPrompt":
				m.DismissPrompt()
			case "extensionClosePopup":
				m.ClosePopup()
			case "extensionPin":
				m.Pin(c.ID, c.On)
			case "extensionDismissRefused":
				m.DismissRefused()
			case "extensionDismissPartly":
				m.DismissPartly()
			case "extensionDetails":
				m.DismissPartly()
				a.Settings.OpenSection(w, "extensions", map[string]any{"t": "extensionDetails", "extension": c.ID})
			case "extensionAllow":
				m.Allow(c.ID)
			case "extensionKeepOff":
				m.KeepOff()
			case "extensionTurnOnAnyway":
				m.TurnOnAnyway()
			case "extensionAskRemove":
				m.AskRemove()
			case "extensionDismissMarked":
				m.DismissMarked()
			case "extensionLaterMarked":
				m.LaterMarked()
			case "extensionOpenStore":
				a.Tabs.OpenBeside(a.Tabs.ActiveIn(w), links.WebStore)
			case "extensionsManage":
				a.Settings.OpenSection(w, "extensions")
			default:
				return false
			}
			return true
		},
	}
}

// The settings page's part: the extension manager's view in its snapshot, and its commands.
func extensionsSettingsPart(a *App, m *extensions.Manager) settings.Part {
	return settings.Part{
		Snapshot: func(into map[string]any) { into["extensions"] = m.View() },
		Handle: func(tab engine.TabID, t string, msg []byte) bool {
			var c extensionCommand
			json.Unmarshal(msg, &c)
			switch t {
			case "extensionOpenStore":
				// The store is a website, which the settings page opens as it opens any.
				a.Tabs.OpenBeside(tab, links.WebStore)
			case "extensionOptions":
				if e, _ := m.Get(c.ID); e.OptionsPage != "" {
					a.Tabs.OpenBeside(tab, e.OptionsPage)
				}
			case "extensionLoadUnpacked":
				m.LoadUnpacked(a.Tabs.WindowOf(tab))
			case "extensionInstallPackage":
				m.InstallPackage(a.Tabs.WindowOf(tab))
			case "extensionDismissError":
				m.DismissError()
			case "extensionRemove":
				m.Remove(c.ID)
			case "extensionSetEnabled":
				m.SetEnabled(c.ID, c.On)
			case "extensionSetUserScripts":
				m.SetUserScripts(c.ID, c.On)
			case "extensionSetNotifications":
				m.SetNotifications(c.ID, c.On)
			case "extensionPin":
				m.Pin(c.ID, c.On)
			default:
				return false
			}
			return true
		},
	}
}

// importStore is the extension manager as Import brings extensions over through it.
type importStore struct{ m *extensions.Manager }

func (s importStore) Installed(id string) bool {
	_, ok := s.m.Get(id)
	return ok
}

func (s importStore) Drop(ids []string) { s.m.DropFromStore(ids) }

func (s importStore) Install(id string, done func(failed string)) {
	s.m.InstallFromStore(id, func(r engine.InstallResult) {
		failed := r.Error
		if r.Cancelled {
			failed = "cancelled"
		}
		done(failed)
	})
}
