package mockengine

import "projectb/engine"

// OpenDevTools records the tab whose developer tools the app opened.
func (e *Engine) OpenDevTools(tab engine.TabID) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.inspected = append(e.inspected, tab)
}

// Inspected are the tabs whose developer tools the app opened, in order.
func (e *Engine) Inspected() []engine.TabID {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.TabID(nil), e.inspected...)
}
