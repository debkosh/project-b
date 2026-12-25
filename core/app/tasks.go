package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"projectb/engine"
	"projectb/memory"
	"projectb/sleep"
	"projectb/tabs"
	"projectb/timeline"
	"projectb/tones"
)

// The task manager (docs/sleeping-tabs.md): a page of ours that says how much memory the app
// uses, and what each tab does. The page asks for a reading while it is on screen; Go gives
// the rows and their words.

const tasksPage = "tasks"

type tasks struct {
	a *App
	e engine.Engine
	// waiting are the pages that asked for the reading under way.
	waiting map[engine.TabID]bool
	// shown are the pages open.
	shown map[engine.TabID]bool
}

// task is a tab on the page.
type task struct {
	ID     engine.TabID `json:"id"`
	Title  string       `json:"title"`
	Site   string       `json:"site"`
	Icon   string       `json:"icon,omitempty"`
	Asleep bool         `json:"asleep,omitempty"`
	// Note is why it stays awake, or how long since it was looked at.
	Note string `json:"note,omitempty"`
	// Sleeps says Sleep can be pressed: it is awake and not on screen.
	Sleeps bool `json:"sleeps,omitempty"`
}

// taskRow is one row of the list: a tab, tabs that share their memory, or what several embed.
type taskRow struct {
	Tabs     []task   `json:"tabs"`
	Bytes    int64    `json:"bytes"`
	Embedded bool     `json:"embedded,omitempty"`
	Sites    []string `json:"sites,omitempty"`
}

func newTasks(a *App, e engine.Engine) *tasks {
	t := &tasks{a: a, e: e, waiting: map[engine.TabID]bool{}, shown: map[engine.TabID]bool{}}
	a.Prefs.OnThemeChanged(func(theme string) { t.sendAll(map[string]any{"t": "theme", "theme": theme}) })
	a.Window.OnColorChanged(func(c string) { t.sendAll(map[string]any{"t": "tones", "tones": tones.Of(c)}) })
	a.Tabs.OnClosed(func(tab tabs.Tab) {
		delete(t.shown, tab.ID)
		delete(t.waiting, tab.ID)
	})
	return t
}

func (t *tasks) sendAll(v any) {
	for id := range t.shown {
		t.a.pages.send(id, v)
	}
}

// soon reads again for every page open, after a change its next reading would be late for.
func (t *tasks) soon() {
	for id := range t.shown {
		t.read(id)
	}
}

// read asks for a reading for a page, or joins the one under way.
func (t *tasks) read(tab engine.TabID) {
	under := len(t.waiting) > 0
	t.waiting[tab] = true
	if !under {
		t.e.ReadMemory()
	}
}

func (t *tasks) handle(tab engine.TabID, msg []byte) {
	var m struct {
		T  string       `json:"t"`
		ID engine.TabID `json:"id"`
	}
	if err := json.Unmarshal(msg, &m); err != nil {
		timeline.Warnf("tasks: bad message: %v", err)
		return
	}
	switch m.T {
	case "timeline":
		timeline.FromPage(tasksPage, msg)
	case "ready":
		t.shown[tab] = true
		t.a.pages.send(tab, map[string]any{"t": "snapshot", "theme": t.a.Prefs.Theme(), "tones": tones.Of(t.a.Window.Color()), "platform": t.a.Commands.Platform()})
		t.read(tab)
	case "read":
		t.read(tab)
	case "show":
		if w := t.a.Tabs.WindowOf(m.ID); w != 0 {
			t.a.Tabs.Activate(m.ID)
			t.a.Window.Request(w, engine.WindowFront)
		}
	case "sleep":
		t.a.sleepers.ask(t.a.Tabs.WindowOf(tab), m.ID)
		t.read(tab)
	case "closeTab":
		t.a.Tabs.AskToClose(m.ID, false)
		t.read(tab)
	default:
		timeline.Warnf("tasks: %q, which it has no use for", m.T)
	}
}

// heard gives the pages that asked what was read. With nothing read they keep what they show.
func (t *tasks) heard(m engine.Memory) {
	to := t.waiting
	t.waiting = map[engine.TabID]bool{}
	v := map[string]any{"t": "failed"}
	if len(m.Processes) > 0 {
		v = t.usage(m)
	}
	for id := range to {
		t.a.pages.send(id, v)
	}
}

func (t *tasks) usage(m engine.Memory) map[string]any {
	web := map[engine.TabID]tabs.Tab{}
	asleep := []task{}
	inUse := t.a.sleepers.inUse()
	for _, tab := range t.a.Tabs.All() {
		if tab.Page != "" || tab.URL == "" {
			continue
		}
		web[tab.ID] = tab
		if tab.Asleep {
			asleep = append(asleep, t.task(tab, inUse))
		}
	}
	u := memory.Read(m, func(id engine.TabID) bool { _, ok := web[id]; return ok })
	rows := []taskRow{}
	for _, r := range u.Rows {
		row := taskRow{Tabs: []task{}, Bytes: r.Bytes, Embedded: r.Embedded, Sites: r.Sites}
		for _, id := range r.Tabs {
			row.Tabs = append(row.Tabs, t.task(web[id], inUse))
		}
		rows = append(rows, row)
	}
	// One just put to sleep may still have its process, which its row shows until it ends.
	asleep = slices.DeleteFunc(asleep, func(s task) bool {
		return slices.ContainsFunc(rows, func(r taskRow) bool {
			return !r.Embedded && slices.ContainsFunc(r.Tabs, func(x task) bool { return x.ID == s.ID })
		})
	})
	return map[string]any{"t": "usage", "total": u.Total, "tabs": u.Tabs, "computer": m.Computer, "rows": rows, "asleep": asleep, "own": u.Own}
}

func (t *tasks) task(tab tabs.Tab, inUse []engine.TabID) task {
	k := task{ID: tab.ID, Title: titleOf(tab), Site: siteOf(tab.URL), Icon: tab.Favicon, Asleep: tab.Asleep}
	if tab.Asleep {
		return k
	}
	if slices.Contains(inUse, tab.ID) {
		k.Note = "On screen"
		return k
	}
	k.Sleeps = canSleep(tab)
	k.Note = awakeNote(t.a.sleepers.keeps(tab.ID), t.a.sleepers.m.Unused(tab.ID))
	return k
}

// awakeWords is each reason as the page says it, those that say most first. Those not here
// pass by themselves, as a load does, or are said another way.
var awakeWords = []struct {
	why   sleep.Reason
	words string
}{
	{sleep.Call, "in a call"},
	{sleep.Playing, "playing"},
	{sleep.Floating, "its video floats"},
	{sleep.Typed, "something typed in it"},
	{sleep.Leave, "changes not saved"},
	{sleep.Downloading, "downloading"},
	{sleep.Asking, "waiting for an answer"},
	{sleep.Pinned, "pinned"},
	{sleep.Notifications, "can send notifications"},
	{sleep.Document, "a PDF"},
	{sleep.DevTools, "developer tools open"},
	{sleep.Device, "using a device"},
	{sleep.Unknown, "can't tell if something is typed in it"},
}

// awakeNote is a tab's second line: why it stays awake, or how long it has gone unused.
func awakeNote(why []sleep.Reason, unused time.Duration) string {
	var words []string
	for _, w := range awakeWords {
		if slices.Contains(why, w.why) {
			words = append(words, w.words)
		}
	}
	if len(words) > 0 {
		return "Stays awake: " + strings.Join(words, ", ")
	}
	switch {
	case unused < time.Minute:
		return "Looked at just now"
	case unused < time.Hour:
		return fmt.Sprintf("Looked at %s ago", count(int(unused/time.Minute), "minute"))
	case unused < 24*time.Hour:
		return fmt.Sprintf("Looked at %s ago", count(int(unused/time.Hour), "hour"))
	}
	return fmt.Sprintf("Looked at %s ago", count(int(unused/(24*time.Hour)), "day"))
}
