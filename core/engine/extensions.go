//go:build extensions

package engine

// Extension is one installed extension, as the engine reads it from its package.
type Extension struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	// Failed says its background couldn't start when it was last loaded, as one that uses an
	// API this browser doesn't have: some or all of it doesn't work.
	Failed bool `json:"failed"`
	// Unpacked says it was loaded from a folder, which Path names.
	Unpacked bool   `json:"unpacked"`
	Path     string `json:"path"`
	// Asks is what an update asks for that the user hasn't agreed to, as the manifest names
	// it. While there is any the extension is off; turning it on asks with an InstallPrompt.
	Asks []string `json:"asks"`
	// Mark is why the store took it down, or warns of it: "malware", "policy" or "unwanted", or
	// "". MarkedOff says the engine turned it off for that, and the person hasn't since said to
	// keep it off, nor had it off before. Turning it on is the app's to ask about.
	Mark      string `json:"mark"`
	MarkedOff bool   `json:"markedOff"`
	// UserScripts is "on" or "off" for one that runs scripts the person gives it, as Tampermonkey
	// does, which it may once SetUserScripts allows it, and "" for any other.
	UserScripts string `json:"userScripts"`
	// DevtoolsPanel is one that adds panels to the developer tools, which ours don't show.
	DevtoolsPanel bool `json:"devtoolsPanel"`
	// Icon is a data: URL, or "" when the package has none.
	Icon string `json:"icon"`
	// Permissions and Hosts are the names and host patterns its manifest asks for.
	Permissions []string `json:"permissions"`
	Hosts       []string `json:"hosts"`
	// Sites is every host pattern it reaches: Hosts, and where its scripts run in pages. For
	// telling the person; what it may ask of the browser goes by Hosts.
	Sites []string `json:"sites"`
	// What its toolbar button starts with. Popup and OptionsPage are URLs, or "".
	HasAction   bool               `json:"hasAction"`
	ActionTitle string             `json:"actionTitle"`
	ActionPopup string             `json:"actionPopup"`
	ActionIcon  string             `json:"actionIcon"`
	OptionsPage string             `json:"optionsPage"`
	Commands    []ExtensionCommand `json:"commands"`
}

// ExtensionCommand is a command an extension's manifest declares.
type ExtensionCommand struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// InstallPrompt is the engine asking whether to install a package it has unpacked, or,
// with Remove, whether to remove an extension a store's page asked to remove, or, with
// Update, whether to allow what an extension's update asks for, which Permissions lists.
type InstallPrompt struct {
	ID          int64    `json:"-"`
	Extension   string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Icon        string   `json:"icon"`
	Permissions []string `json:"permissions"` // Names, and the host patterns of every site it reaches.
	Remove      bool     `json:"remove"`
	Update      bool     `json:"update"`
	More        bool     `json:"more"` // The extension asks for Permissions itself, while it runs.
	File        bool     `json:"file"` // The package is a file the person picked, which no store vouches for.
}

// InstallResult is how an install or a load ended. An install a store's page began is told
// of only when it fails, with no Path and its extension's id. A person who declines the prompt gets
// Cancelled; anything else that stops it is in Error.
type InstallResult struct {
	Path      string // The package or folder it was asked with.
	Extension string // The id, once installed.
	Error     string
	Cancelled bool
}

// ExtensionCall is an extension calling one of the browser's own APIs, such as
// "tabs.query". Args is the JSON list of its arguments. Tab is the tab the caller runs
// in, or zero for a popup or a background script.
type ExtensionCall struct {
	Extension string
	Name      string
	Args      string
	Tab       TabID
}

// PathKind is what ChoosePath lets the user pick.
type PathKind int

const (
	PathFolder PathKind = iota + 1
	PathPackage
)

// Extensions is what the app can ask an engine that runs extensions. The engine keeps
// what is installed in its own storage and brings it back at the next start.
type Extensions interface {
	SetExtensionsListener(l ExtensionsListener)

	// InstallExtension installs a package file. The engine asks with an InstallPrompt
	// first, and says how it ended with ExtensionInstallDone.
	InstallExtension(path string)
	// InstallExtensionFromStore installs an extension of the store by its id: the engine
	// fetches its package from the store and installs it as InstallExtension does, with
	// the same prompt. ExtensionInstallDone has the id as its Path.
	InstallExtensionFromStore(id string)
	// CheckExtensionUpdates brings the extensions that came from the store up to date, in
	// its own time and with no prompt. One whose newer version asks for more than the user
	// agreed to is installed turned off, with what it asks for in Asks.
	CheckExtensionUpdates()
	AnswerInstallPrompt(prompt int64, accept bool)
	// LoadUnpackedExtension loads an extension from its folder, with no prompt.
	LoadUnpackedExtension(dir string)
	UninstallExtension(id string)
	SetExtensionEnabled(id string, on bool)
	// SetUserScripts allows an extension to run the scripts the person gives it, or no longer.
	SetUserScripts(id string, on bool)
	Extensions() []Extension

	// DispatchExtensionEvent fires an event such as "tabs.onUpdated" in one extension.
	// args is the JSON list of the listener's arguments. pressed is the tab the person had in
	// front when they pressed something of the extension's, for the event that tells of it, else
	// 0: the event then waits until what PressExtension gave has reached every process.
	DispatchExtensionEvent(id, event, args string, pressed TabID)
	// PressExtension says the person pressed something of an extension's over a tab: its button,
	// or its item in the page's menu. One with the activeTab permission may then see that tab and
	// act in it, until the tab goes to another site.
	PressExtension(id string, tab TabID)
	// SeesPressedTab says whether PressExtension's word still holds for a tab, at the page it shows
	// and at url, the address it is on its way to or is at.
	SeesPressedTab(id string, tab TabID, url string) bool

	// OpenExtensionPopup shows an extension's page in a view of its own over a window,
	// under the anchor, a rectangle in that window's coordinates. There is one popup at a
	// time. It closes when the user clicks elsewhere or it closes itself, and the engine
	// says so.
	OpenExtensionPopup(w WindowID, id, url string, anchor Rect)
	CloseExtensionPopup()

	// ChoosePath asks the user for a folder or a package file, on a window. PathChosen
	// answers.
	ChoosePath(w WindowID, kind PathKind)
}

// ExtensionsListener is what such an engine tells the app. There is exactly one.
type ExtensionsListener interface {
	// ExtensionsChanged says the installed extensions, or what the engine says about
	// one of them, changed.
	ExtensionsChanged()
	ExtensionInstallPrompt(p InstallPrompt)
	ExtensionInstallDone(r InstallResult)
	// ExtensionCall answers a call: its result as JSON, "" for none, or an error.
	ExtensionCall(c ExtensionCall) (result, err string)
	// ExtensionBlockedCount says how many requests an extension's rules have blocked in
	// a tab's page, for an extension that asked to show that on its button.
	ExtensionBlockedCount(id string, tab TabID, count int)
	ExtensionPopupClosed()
	// PathChosen carries what the user picked, or "" when they picked nothing.
	PathChosen(path string)
}
