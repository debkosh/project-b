package app

import "projectb/engine"

// print prints a tab's page through the system's panel. A document's page lays its own pages out first, and
// what the panel gets is drawn from that page as any page is: the file itself is read nowhere else.
func (a *App) print(e engine.Engine, tab engine.TabID) {
	if t, _ := a.Tabs.Get(tab); !t.Document {
		e.Print(tab)
		return
	}
	a.Documents.Paper(tab, func() {
		if a.PrintRequested(tab) {
			e.Print(tab)
		}
	})
}

// PrintRequested lets a page print itself, as its window.print() asks, while its tab is the
// one its window shows: a tab in the background waits for no panel the person can't see.
// What prints and the panel are the engine's, as for Print… (docs/daily-driver.md).
func (a *App) PrintRequested(tab engine.TabID) bool {
	w := a.Tabs.WindowOf(tab)
	return w != 0 && a.Tabs.ActiveIn(w) == tab
}
