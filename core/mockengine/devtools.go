package mockengine

import "projectb/engine"

// OpenDevTools records the tab whose developer tools the app opened, and with inspect that
// they were for what its menu was on.
func (e *Engine) OpenDevTools(tab engine.TabID, inspect bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.inspected = append(e.inspected, tab)
	if inspect {
		e.inspectedAt = append(e.inspectedAt, tab)
	}
}

// Inspected are the tabs whose developer tools the app opened, in order.
func (e *Engine) Inspected() []engine.TabID {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.TabID(nil), e.inspected...)
}

// InspectedAt are the tabs whose developer tools the app opened on what a menu was on.
func (e *Engine) InspectedAt() []engine.TabID {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.TabID(nil), e.inspectedAt...)
}
