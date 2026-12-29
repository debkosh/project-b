package mockengine

import "projectb/engine"

// CreateTools makes a tab of ours for a tab's developer tools, and records which it was for.
func (e *Engine) CreateTools(tab engine.TabID) engine.TabID {
	e.mu.Lock()
	e.inspected = append(e.inspected, tab)
	e.mu.Unlock()
	return e.CreateInternalTab()
}

// InspectMenuTarget records the tab whose tools were to show what its menu was on.
func (e *Engine) InspectMenuTarget(tab engine.TabID) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.inspectedAt = append(e.inspectedAt, tab)
}

// Inspected are the tabs the app had developer tools made for, in order.
func (e *Engine) Inspected() []engine.TabID {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.TabID(nil), e.inspected...)
}

// InspectedAt are the tabs whose tools were to show what a menu was on, in order.
func (e *Engine) InspectedAt() []engine.TabID {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.TabID(nil), e.inspectedAt...)
}
