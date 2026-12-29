package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"time"

	"projectb/downloads"
	"projectb/engine"
	"projectb/relaunch"
	"projectb/shell"
	"projectb/shells"
	"projectb/sites"
	"projectb/tabs"
	"projectb/timeline"
)

// Closing many pages at once, and quitting (docs/leave-site.md). Each page about to go is
// asked, silently, whether it would lose something; only when one would, or a quit would
// stop a download, does the person get a question, one for the whole action. With nothing
// to lose the action runs at once.

// leaveLimit is how long every page together has to answer. Content gives a page that hangs
// half a second; this is for whatever else could keep an answer from coming.
const leaveLimit = 2 * time.Second

// systemLimit is how long a logout is held for the person's answer. macOS waits 45 seconds
// for an app, then offers to force it to quit, unsaved work and all; told no before that, it
// says what stopped it and offers to try again.
const systemLimit = 40 * time.Second

// leaveNamed is how many pages, and how many downloads, the question names.
const leaveNamed = 3

// leaveQuestion is the question as the shells see it. Lists are its pages, then its
// downloads, each absent with none.
type leaveQuestion struct {
	ID    int         `json:"id"`
	Title string      `json:"title"`
	Lists []leaveList `json:"lists"`
	Stay  string      `json:"stay"`
	Leave string      `json:"leave"`
}

// leaveList is what would be lost of one kind: a line over it, the rows, and how many more
// there are, in words.
type leaveList struct {
	Kind  string     `json:"kind"` // pages or downloads
	Line  string     `json:"line"`
	Items []leaveRow `json:"items"`
	More  string     `json:"more,omitempty"`
	// Others are the other profiles', a line each: "2 pages in Work".
	Others []leaveRow `json:"others,omitempty"`
}

// leaveRow is a page, by its title, its site as Note and its icon, "" for none; or a file,
// how far it is as Note.
type leaveRow struct {
	Name string `json:"name"`
	Note string `json:"note"`
	Icon string `json:"icon,omitempty"`
}

// leave is one action that closes pages.
type leave struct {
	title string // the question
	stay  string // its answers
	leave string
	// window is the one that asks.
	window engine.WindowID
	tabs   []engine.TabID
	// quits: the app ends, and its downloads with it. always: the person is asked even with
	// nothing to lose, as a phone asks before it closes a group.
	quits, always bool
	// line says what would be lost in place of the lists of pages and downloads.
	line string
	// systemEnds is a logout, a restart or a shutdown: a download alone is no reason to hold
	// it up, and staying refuses it.
	systemEnds bool
	// others asks the profiles' other copies, which a relaunch for an update ends too.
	others func() []relaunch.Loss
	do     func()
}

// loss is what closing some tabs would lose: those of them with unsaved work and, for a
// relaunch of every profile's copy, what the other copies said.
type loss struct {
	unsaved map[engine.TabID]bool
	others  []relaunch.Loss
}

// probe is one round of asking pages: those yet to answer, and what is known so far.
type probe struct {
	tabs     []engine.TabID
	waiting  map[engine.TabID]bool
	copies   bool // the other copies are yet to answer
	loss     loss
	answered func(loss)
}

// leavings runs one such action at a time. Main thread.
type leavings struct {
	a      *App
	e      engine.Engine
	probes map[*probe]bool
	now    *leave
	loss   loss
	// asks numbers the questions, so an answer to an earlier one is no answer to this.
	asks     int
	question *leaveQuestion
}

// probe asks the pages of tabs, together, whether they would lose something, and others,
// when set, what the other copies would. answered runs once, at once when no page has
// anything to say, else when all have answered or after leaveLimit.
func (q *leavings) probe(tabs []engine.TabID, others func() []relaunch.Loss, answered func(loss)) {
	p := &probe{tabs: tabs, waiting: map[engine.TabID]bool{}, copies: others != nil, answered: answered}
	p.loss.unsaved = map[engine.TabID]bool{}
	q.probes[p] = true
	for _, id := range tabs {
		// A document's page is no judge of the tab's going: it has said already what it holds.
		if t, _ := q.a.Tabs.Get(id); t.Document {
			if q.a.unsavedDocument(id) {
				p.loss.unsaved[id] = true
			}
		} else if q.e.AskUnsaved(id) {
			p.waiting[id] = true
		}
	}
	if others != nil {
		go func() {
			found := others()
			q.e.Post(func() {
				if q.probes[p] {
					p.loss.others, p.copies = found, false
					q.check(p)
				}
			})
		}()
	}
	if q.check(p) {
		return
	}
	time.AfterFunc(leaveLimit, func() { q.e.Post(func() { q.done(p) }) })
}

func (q *leavings) check(p *probe) bool {
	if len(p.waiting) > 0 || p.copies {
		return false
	}
	q.done(p)
	return true
}

func (q *leavings) done(p *probe) {
	if !q.probes[p] {
		return
	}
	delete(q.probes, p)
	// A page at its own "Leave site?" has said it already, and answers nothing more.
	for _, id := range p.tabs {
		if q.a.dialogs.leaving(id) {
			p.loss.unsaved[id] = true
		}
	}
	p.answered(p.loss)
}

func (q *leavings) answered(tab engine.TabID, unsaved bool) {
	for p := range maps.Clone(q.probes) {
		if p.waiting[tab] {
			delete(p.waiting, tab)
			if unsaved {
				p.loss.unsaved[tab] = true
			}
			q.check(p)
		}
	}
}

// ask runs l.do, at once or once its pages have answered and the person has, or never. An
// action asked for while another waits does nothing: that one's question is up. Only a logout
// takes its place.
func (q *leavings) ask(l leave) {
	if q.now != nil {
		if !l.systemEnds {
			return
		}
		// A logout asks afresh: what the question up now was about waits for nothing more.
		w := q.now.window
		q.end()
		q.send(w)
	}
	q.now = &l
	q.probe(l.tabs, l.others, func(lost loss) {
		if q.now == &l {
			q.settle(lost)
		}
	})
}

// settle has every answer: it does the action, or asks the person.
func (q *leavings) settle(lost loss) {
	l := q.now
	lists := q.lists(l.tabs, lost, l.quits)
	if l.line != "" {
		lists = []leaveList{{Kind: "words", Line: l.line, Items: []leaveRow{}}}
	}
	if !l.always && (len(lists) == 0 || l.systemEnds && len(lost.unsaved) == 0) {
		q.end()
		l.do()
		return
	}
	if l.systemEnds {
		// The question stays up, and its other answer still quits.
		time.AfterFunc(systemLimit, func() {
			q.e.Post(func() {
				if q.now == l {
					q.refuse()
				}
			})
		})
	}
	q.asks++
	q.loss = lost
	q.question = &leaveQuestion{ID: q.asks, Title: l.title, Lists: lists, Stay: l.stay, Leave: l.leave}
	// A page in full screen covers the shell, and the question with it.
	q.a.fulls.back(l.window)
	if l.quits {
		q.a.Window.Request(l.window, engine.WindowFront)
	}
	q.send(l.window)
}

// lists is the loss in words: the pages, and with quits the downloads, which would stop.
func (q *leavings) lists(ids []engine.TabID, lost loss, quits bool) []leaveList {
	out := []leaveList{}
	var pages, files []leaveRow
	for _, id := range ids {
		if t, ok := q.a.Tabs.Get(id); ok && lost.unsaved[id] {
			pages = append(pages, leaveRow{Name: titleOf(t), Note: siteOf(t.URL), Icon: t.Favicon})
		}
	}
	if quits {
		for _, d := range q.a.Downloads.List() {
			if d.State == "progress" {
				files = append(files, leaveRow{Name: d.Name, Note: farOf(d)})
			}
		}
	}
	// Another profile's are counted, never named.
	nPages, nFiles := len(pages), len(files)
	var others, otherFiles []leaveRow
	for _, o := range lost.others {
		if o.Pages > 0 {
			nPages += o.Pages
			others = append(others, leaveRow{Name: count(o.Pages, "page") + " in " + o.Name})
		}
		if o.Downloads > 0 {
			nFiles += o.Downloads
			otherFiles = append(otherFiles, leaveRow{Name: count(o.Downloads, "download") + " in " + o.Name})
		}
	}
	if nPages > 0 {
		line := "Changes on these pages may not be saved:"
		if nPages == 1 {
			line = "Changes on this page may not be saved:"
		}
		out = append(out, listOf("pages", line, pages, others))
	}
	if nFiles > 0 {
		line := "These downloads will stop:"
		if nFiles == 1 {
			line = "This download will stop:"
		}
		out = append(out, listOf("downloads", line, files, otherFiles))
	}
	return out
}

// listOf names the first leaveNamed rows; the other profiles' lines come after, whole.
func listOf(kind, line string, rows, others []leaveRow) leaveList {
	l := leaveList{Kind: kind, Line: line}
	if n := len(rows) - leaveNamed; n > 0 {
		rows, l.More = rows[:leaveNamed], fmt.Sprintf("and %d more", n)
	}
	l.Items, l.Others = append([]leaveRow{}, rows...), others
	return l
}

func titleOf(t tabs.Tab) string { return cmp.Or(t.Label(), t.URL) }

// siteOf is an address's host as the shells name a site.
func siteOf(address string) string {
	if u, err := url.Parse(address); err == nil && u.Host != "" {
		return sites.Name(u.Host)
	}
	return ""
}

// farOf is how far a download is, "38%", or "Paused, 71%"; one whose size isn't known says
// only whether it is paused.
func farOf(d downloads.Item) string {
	far := ""
	if d.Total > 0 {
		far = fmt.Sprintf("%d%%", d.Received*100/d.Total)
	}
	switch {
	case d.Paused && far != "":
		return "Paused, " + far
	case d.Paused:
		return "Paused"
	}
	return far
}

func (q *leavings) end() { q.now, q.question, q.loss = nil, nil, loss{} }

// answer is the person's: leave does the action, and staying shows the first page named.
func (q *leavings) answer(id int, leave bool) {
	if q.question == nil || q.question.ID != id {
		return
	}
	l, unsaved := q.now, q.loss.unsaved
	q.end()
	q.send(l.window)
	if leave {
		l.do()
		return
	}
	if l.systemEnds {
		q.refuse()
	}
	if l.always {
		return
	}
	for _, t := range l.tabs {
		if unsaved[t] && q.a.Tabs.WindowOf(t) != 0 {
			q.a.Tabs.Activate(t)
			if w := q.a.Tabs.WindowOf(t); w != l.window {
				q.a.Window.Request(w, engine.WindowFront)
			}
			return
		}
	}
}

// up is whether window w shows the question, which then has the keyboard.
func (q *leavings) up(w engine.WindowID) bool {
	return q.now != nil && q.now.window == w && q.question != nil
}

// refuse tells macOS no: it stays logged in, and names the app as the reason.
func (q *leavings) refuse() {
	timeline.Infof("app: the logout, restart or shutdown is refused")
	q.e.RefuseQuit()
}

// windowGone drops the action whose question that window showed.
func (q *leavings) windowGone(w engine.WindowID) {
	if q.now != nil && q.now.window == w {
		if q.now.systemEnds {
			q.refuse()
		}
		q.end()
	}
}

func (q *leavings) send(w engine.WindowID) {
	q.a.Shell.SendTo(w, map[string]any{"t": "leaving", "leaving": q.question})
}

func (q *leavings) shellPart() shell.Part {
	return shell.Part{
		Snapshot: func(into map[string]any) {
			var shown *leaveQuestion
			if q.now != nil && q.now.window == q.a.Shell.Snapshotting() {
				shown = q.question
			}
			into["leaving"] = shown
		},
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			var c struct {
				ID    int            `json:"id"`
				Leave bool           `json:"leave"`
				Group string         `json:"group"`
				Ask   bool           `json:"ask"`
				Spare *string        `json:"spare"`
				IDs   []engine.TabID `json:"ids"`
			}
			switch t {
			case "answerLeaving":
				json.Unmarshal(msg, &c)
				q.answer(c.ID, c.Leave)
			case "closeGroup":
				json.Unmarshal(msg, &c)
				q.a.closeGroup(w, c.Group, c.Ask, c.Spare)
			case "closeTabs":
				json.Unmarshal(msg, &c)
				q.a.closeTabs(w, c.IDs)
			default:
				return false
			}
			return true
		},
	}
}

// CloseWindow is a person, or an extension, closing window w. The last browser window's close
// is a quit.
func (a *App) CloseWindow(w engine.WindowID) {
	if !slices.Contains(a.Tabs.Windows(), w) {
		return
	}
	l := leave{title: "Close this window?", stay: "Stay", leave: "Close window", window: w, tabs: a.Tabs.IDsIn(w),
		do: func() { a.Window.Request(w, engine.WindowClose) }}
	if len(a.Tabs.Windows()) == 1 {
		l.title, l.leave, l.quits = "Quit Project B?", "Quit", true
	}
	a.leavings.ask(l)
}

// leaveApp is a quit of the person's, or a relaunch: every page is asked, and do ends the app.
func (a *App) leaveApp(title, answer string, others func() []relaunch.Loss, do func()) {
	a.leaveAll(leave{others: others, title: title, leave: answer, do: do})
}

func (a *App) leaveAll(l leave) {
	if len(a.Tabs.Windows()) == 0 {
		l.do()
		return
	}
	l.stay, l.window, l.quits = "Stay", a.Tabs.Front(), true
	for _, w := range a.Tabs.Windows() {
		l.tabs = append(l.tabs, a.Tabs.IDsIn(w)...)
	}
	a.leavings.ask(l)
}

func (a *App) askQuit() { a.leaveApp("Quit Project B?", "Quit", nil, a.quit) }

// askRelaunch is before this copy alone starts again, and AskUpdate before a ready release
// is installed, which ends every profile's copy; a phone hands it to Android's installer.
func (a *App) askRelaunch(do func()) { a.leaveApp("Relaunch Project B?", "Relaunch", nil, do) }

func (a *App) AskUpdate(do func()) {
	if shells.OnAndroid {
		a.leaveApp("Install the update?", "Install", nil, do)
		return
	}
	a.leaveApp("Relaunch Project B?", "Relaunch", a.otherCopies, do)
}

// Loss counts what quitting this copy would lose, for a copy of another profile that is about
// to relaunch them all. It is asked off the main thread, and answers there.
func (a *App) Loss() relaunch.Loss {
	found := make(chan relaunch.Loss, 1)
	a.leavings.e.Post(func() {
		var ids []engine.TabID
		for _, w := range a.Tabs.Windows() {
			ids = append(ids, a.Tabs.IDsIn(w)...)
		}
		a.leavings.probe(ids, nil, func(lost loss) {
			l := relaunch.Loss{Pages: len(lost.unsaved)}
			for _, d := range a.Downloads.List() {
				if d.State == "progress" {
					l.Downloads++
				}
			}
			found <- l
		})
	})
	return <-found
}

// workspaceLoss says what deleting a workspace would lose on its open pages.
func (q *leavings) workspaceLoss(id string, told func([]leaveList)) {
	var ids []engine.TabID
	for _, t := range q.a.Tabs.All() {
		if t.Page == "" && t.Workspace == id {
			ids = append(ids, t.ID)
		}
	}
	q.probe(ids, nil, func(lost loss) { told(q.lists(ids, lost, false)) })
}

// closeGroup closes a group's tabs. With always, a phone's, the person is asked either way.
// spare, when set, is the workspace a new tab opens in first when the group's are the last
// tabs, for a shell whose window never goes without one.
func (a *App) closeGroup(w engine.WindowID, group string, always bool, spare *string) {
	ids := a.Tabs.GroupTabs(group)
	if len(ids) == 0 {
		return
	}
	l := closing(w, ids, func() {
		a.Shell.Interaction(w, "tab.close", func() {
			if spare != nil && len(a.Tabs.GroupTabs(group)) == len(a.Tabs.AllIn(w)) {
				a.Tabs.CreateIn(w, *spare)
			}
			a.Tabs.CloseGroup(group)
		})
	})
	if l.always = always; always {
		l.stay = "Cancel"
	}
	a.leavings.ask(l)
}

// closeTabs closes several tabs at once, as Close Other Tabs does.
func (a *App) closeTabs(w engine.WindowID, ids []engine.TabID) {
	a.leavings.ask(closing(w, ids, func() {
		a.Shell.Interaction(w, "tab.close", func() {
			for _, id := range ids {
				a.Tabs.Close(id)
			}
		})
	}))
}

func closing(w engine.WindowID, ids []engine.TabID, do func()) leave {
	title, answer := fmt.Sprintf("Close %d tabs?", len(ids)), "Close tabs"
	if len(ids) == 1 {
		title, answer = "Close this tab?", "Close tab"
	}
	return leave{title: title, stay: "Stay", leave: answer, window: w, tabs: ids, do: do}
}

func (a *App) UnsavedAnswered(tab engine.TabID, unsaved bool) { a.leavings.answered(tab, unsaved) }

// WindowCloseAsked is the window's own close button, and QuitAsked the OS's, as the Dock's Quit.
func (a *App) WindowCloseAsked(w engine.WindowID) { a.CloseWindow(w) }
func (a *App) QuitAsked(systemEnds bool) {
	if systemEnds {
		timeline.Infof("app: asked to quit for a logout, a restart or a shutdown")
	} else {
		timeline.Infof("app: asked to quit by the OS")
	}
	a.leaveAll(leave{title: "Quit Project B?", leave: "Quit", systemEnds: systemEnds, do: a.quit})
}
