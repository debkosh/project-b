package tabs

import (
	"strings"
	"time"

	"projectb/engine"
)

// HTTPS first (docs/https-first.md): a web tab's navigation to an http address is tried over
// https first, as the policy says; one whose try fails loads over http with no word, or is
// stopped, and the tab's notice, kind "http", asks before it loads.

// HTTPSFirst is the policy the tabs follow, the app's.
type HTTPSFirst interface {
	// Try is whether a navigation in workspace to u, an http address, goes over https
	// first: not for a host allowed there, which a visit keeps allowed.
	Try(workspace, u string) bool
	// Warn is whether a failed try asks first: Settings' Warn before sites without HTTPS.
	Warn() bool
	// Allow allows u's host over http in workspace.
	Allow(workspace, u string)
	// Until is when u's host stops being allowed over http in workspace, zero for one that
	// isn't.
	Until(workspace, u string) time.Time
}

// SetHTTPSFirst gives the tabs the policy. Without one nothing is tried over https.
func (m *Manager) SetHTTPSFirst(p HTTPSFirst) { m.httpsFirst = p }

// httpsAnswer is what a navigation the gates let through becomes: tried over https first
// when it is a web tab's to an http address the policy tries.
func (m *Manager) httpsAnswer(t *Tab, u string) engine.Navigation {
	if t.Page == "" && m.httpsFirst != nil && strings.HasPrefix(u, "http://") && m.httpsFirst.Try(t.Workspace, u) {
		return engine.NavigationUpgrade
	}
	return engine.NavigationProceed
}

// HandleHTTPSFailed answers the engine about a navigation of tab id's whose https try
// failed: with the warning off, u loads over http and its host is allowed; with it on, the
// navigation stops, and the tab's notice asks.
func (m *Manager) HandleHTTPSFailed(id engine.TabID, nav int64, u string, why engine.HTTPSWhy) bool {
	t := m.tabs[id]
	if t == nil || m.httpsFirst == nil {
		return false
	}
	t.URL = address(u)
	if !m.httpsFirst.Warn() {
		m.httpsFirst.Allow(t.Workspace, u)
		m.changed(t)
		return true
	}
	m.httpOnly[id] = t.URL
	t.Loading = false
	m.changed(t)
	return false
}

// httpAllowedUntil is the Unix time in milliseconds t's page's host stops being allowed
// over http, for the site panel's row, 0 for none.
func (m *Manager) httpAllowedUntil(t *Tab) int64 {
	if m.httpsFirst == nil || t.Page != "" || !strings.HasPrefix(t.URL, "http://") {
		return 0
	}
	until := m.httpsFirst.Until(t.Workspace, t.URL)
	if until.IsZero() {
		return 0
	}
	return until.UnixMilli()
}

// HTTPSChanged tells the shells again of each tab on an http page, as the hosts allowed over
// http changed.
func (m *Manager) HTTPSChanged() {
	for _, t := range m.tabs {
		if strings.HasPrefix(t.URL, "http://") {
			m.changed(t)
		}
	}
}

// httpTitle and httpDetail are the http notice's words (ux, docs/https-first.md).
const (
	httpTitle  = " doesn't support a secure connection"
	httpDetail = "Others on this network could see or change what you send and what the site shows you. On public Wi-Fi, it's safest to visit later."
)
