//go:build extensions

package chromeapi

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"projectb/engine"
	"projectb/system"
)

// chrome.notifications: what an extension shows on the system, with the extension's name on it. The
// rules are Chrome's (notifications_api.cc). The system draws a title, a line under it, a text and
// buttons, so a list and a progress go in the words, and an icon or an image isn't shown.

const (
	// maxNoteID is how long a notification's id may be.
	maxNoteID = 500
	// maxNoteButtons is how many buttons one has: any further is left out.
	maxNoteButtons = 2
	// notePrefix begins the system's id of an extension's notification: the extension's id and the
	// notification's own follow, so a click says whose it is also after a restart.
	notePrefix = "extension-note:"
)

var (
	errNotesOff      = errors.New("The person has turned off this extension's notifications.")
	errNoteRequired  = errors.New("Some of the required properties are missing: type, iconUrl, title and message.")
	errNotePriority  = errors.New("Low-priority notifications are deprecated on this platform.")
	errNoteImage     = errors.New("Image resource provided for notification type != image")
	errNoteItems     = errors.New("List items provided for notification type != list")
	errNoteProgress  = errors.New("The progress value should not be specified for non-progress notification")
	errNoteProgressN = errors.New("The progress value should range from 0 to 100")
)

// noteOptions is what create and update take, of what we use.
type noteOptions struct {
	Type     string  `json:"type"`
	IconURL  *string `json:"iconUrl"`
	Title    *string `json:"title"`
	Message  *string `json:"message"`
	Context  string  `json:"contextMessage"`
	Priority int     `json:"priority"`
	Buttons  []struct {
		Title string `json:"title"`
	} `json:"buttons"`
	ImageURL string `json:"imageUrl"`
	Items    []struct {
		Title   string `json:"title"`
		Message string `json:"message"`
	} `json:"items"`
	Progress *int `json:"progress"`
}

// check refuses what Chrome refuses in given, for a notification of a type.
func (given noteOptions) check(kind string) error {
	switch {
	case given.Priority < 0:
		return errNotePriority
	case given.ImageURL != "" && kind != "image":
		return errNoteImage
	case len(given.Items) > 0 && kind != "list":
		return errNoteItems
	case given.Progress != nil && kind != "progress":
		return errNoteProgress
	case given.Progress != nil && (*given.Progress < 0 || *given.Progress > 100):
		return errNoteProgressN
	}
	return nil
}

// Notifier is the system's notifications (core/system).
type Notifier interface {
	ShowNotification(n system.Notification)
	RemoveNotification(id string)
}

// notes are the extensions' notifications.
type notes struct {
	system Notifier
	// shown is each extension's in this run, by its id for it: what it asked, kept for an update,
	// which names only what changes.
	shown map[string]map[string]map[string]json.RawMessage
	// early is a click that started the app, until its extension has loaded.
	early func()
}

// SetNotifier says where extensions' notifications show.
func (a *API) SetNotifier(n Notifier) {
	a.notes = notes{system: n, shown: map[string]map[string]map[string]json.RawMessage{}}
}

func noteID(extension, id string) string { return notePrefix + extension + ":" + id }

// showNote puts an extension's notification on the system as options say, and keeps them.
func (a *API) showNote(e engine.Extension, id string, options map[string]json.RawMessage) {
	b, _ := json.Marshal(options)
	var o noteOptions
	json.Unmarshal(b, &o)
	title, lines := *o.Title, []string{*o.Message}
	switch {
	case o.Type == "progress" && o.Progress != nil:
		title = fmt.Sprintf("%d%% - %s", *o.Progress, title)
	case o.Type == "list" && len(o.Items) > 0:
		lines = nil
		for _, i := range o.Items {
			lines = append(lines, i.Title+" - "+i.Message)
		}
	}
	if o.Context != "" {
		lines = append(lines, o.Context)
	}
	n := system.Notification{
		ID: noteID(e.ID, id), Group: notePrefix + e.ID, Closes: true,
		Title: title, Subtitle: e.Name, Body: strings.Join(lines, "\n"),
	}
	for i, b := range o.Buttons[:min(len(o.Buttons), maxNoteButtons)] {
		n.Actions = append(n.Actions, system.NoteAction{ID: strconv.Itoa(i), Label: b.Title})
	}
	if a.notes.shown[e.ID] == nil {
		a.notes.shown[e.ID] = map[string]map[string]json.RawMessage{}
	}
	a.notes.shown[e.ID][id] = options
	a.notes.system.ShowNotification(n)
}

// NoteClicked takes a press on a notification of the system's, on the button action, on the
// notification itself with "", or its closing, and says whether it is an extension's. One the
// person has closed is gone; one pressed is the extension's to clear.
func (a *API) NoteClicked(id, action string) bool {
	rest, ok := strings.CutPrefix(id, notePrefix)
	if !ok {
		return false
	}
	extension, note, _ := strings.Cut(rest, ":")
	tell := func() {
		if !a.ext.Notifies(extension) {
			return
		}
		switch action {
		case "":
			a.dispatch(extension, "notifications.onClicked", note)
		case system.NoteClosed:
			delete(a.notes.shown[extension], note)
			a.dispatch(extension, "notifications.onClosed", note, true)
		default:
			button, _ := strconv.Atoi(action)
			a.dispatch(extension, "notifications.onButtonClicked", note, button)
		}
	}
	if _, ok := a.ext.Get(extension); ok {
		tell()
	} else {
		a.notes.early = tell
	}
	return true
}

// NotesChanged takes the notifications of extensions that are off, gone or turned off from
// notifying off the system, and tells a click that waited for its extension.
func (a *API) NotesChanged() {
	for id, shown := range a.notes.shown {
		if a.ext.Notifies(id) {
			continue
		}
		for note := range shown {
			a.notes.system.RemoveNotification(noteID(id, note))
		}
		delete(a.notes.shown, id)
	}
	if early := a.notes.early; early != nil && len(a.ext.Installed()) > 0 {
		a.notes.early = nil
		early()
	}
}

func noteLevel(on bool) string {
	if on {
		return "granted"
	}
	return "denied"
}

// NotifyingChanged tells an extension that the person turned its notifications on or off.
func (a *API) NotifyingChanged(id string, on bool) {
	a.dispatch(id, "notifications.onPermissionLevelChanged", noteLevel(on))
}

func init() {
	// note is a function of an extension that may notify.
	note := func(name string, f func(a *API, c call, e engine.Extension) (any, error)) {
		functions["notifications."+name] = func(a *API, c call) (any, error) {
			if !a.ext.Notifies(c.Extension) {
				return nil, errNotesOff
			}
			return f(a, c, a.caller(c))
		}
	}

	note("create", func(a *API, c call, e engine.Extension) (any, error) {
		var id string
		var o noteOptions
		options := map[string]json.RawMessage{}
		c.arg(0, &id)
		c.arg(1, &o)
		c.arg(1, &options)
		if o.Type == "" || o.IconURL == nil || o.Title == nil || o.Message == nil {
			return nil, errNoteRequired
		}
		if err := o.check(o.Type); err != nil {
			return nil, err
		}
		if o.Type == "image" && o.ImageURL == "" {
			return nil, errNoteImage
		}
		if o.Type == "list" && len(o.Items) == 0 {
			return nil, errNoteItems
		}
		if len(id) > maxNoteID {
			return nil, fmt.Errorf("The notification's ID should be %d characters or less", maxNoteID)
		}
		if id == "" {
			id = rand.Text()
		}
		a.showNote(e, id, options)
		return id, nil
	})

	note("update", func(a *API, c call, e engine.Extension) (any, error) {
		var id string
		c.arg(0, &id)
		old, ok := a.notes.shown[c.Extension][id]
		if !ok {
			return false, nil
		}
		var given, o noteOptions
		var changes map[string]json.RawMessage
		c.arg(1, &given)
		c.arg(1, &changes)
		maps.DeleteFunc(changes, func(_ string, v json.RawMessage) bool { return string(v) == "null" })
		options := maps.Clone(old)
		maps.Copy(options, changes)
		b, _ := json.Marshal(options)
		json.Unmarshal(b, &o)
		if err := given.check(o.Type); err != nil {
			return nil, err
		}
		a.showNote(e, id, options)
		return true, nil
	})

	note("clear", func(a *API, c call, e engine.Extension) (any, error) {
		var id string
		c.arg(0, &id)
		if _, ok := a.notes.shown[e.ID][id]; !ok {
			return false, nil
		}
		delete(a.notes.shown[e.ID], id)
		a.notes.system.RemoveNotification(noteID(e.ID, id))
		return true, nil
	})

	note("getAll", func(a *API, c call, e engine.Extension) (any, error) {
		all := map[string]bool{}
		for id := range a.notes.shown[e.ID] {
			all[id] = true
		}
		return all, nil
	})

	functions["notifications.getPermissionLevel"] = func(a *API, c call) (any, error) {
		return noteLevel(a.ext.Notifies(c.Extension)), nil
	}
}
