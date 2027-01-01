package app_test

import (
	"slices"
	"testing"

	"projectb/licences"
)

// A part's home on Settings' Open source licences opens in a tab beside Settings, and the
// app's own source code too; an id of no part opens nothing.
func TestSettingsOpenLicenceHome(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.openSettings()
	before := len(r.tabsNow(1))
	ours := licences.All().Ours
	part := ours[slices.IndexFunc(ours, func(p licences.Part) bool { return p.URL != "" })]
	r.settings(`{"t":"openLicenceHome","id":"ours/99999"}`)
	r.settings(`{"t":"openLicenceHome","id":"ours"}`)
	r.settings(`{"t":"openLicenceHome","id":"` + part.ID + `"}`)
	opened := map[string]int{}
	tabs := r.tabsNow(1)
	for _, tab := range tabs {
		opened[tab.URL]++
	}
	if len(tabs) != before+2 || opened[licences.Home("ours")] != 1 || opened[part.URL] != 1 {
		t.Fatalf("%d tabs from %d: %+v", len(tabs), before, tabs)
	}
}

// The page gets every part's name as it asks, and a licence as its row opens.
func TestSettingsLicences(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	got, _ := r.openSettings()
	r.settings(`{"t":"licences"}`)
	list := r.waitOn(got, func(m map[string]any) bool { return m["t"] == "licences" })["licences"].(map[string]any)
	if n := len(list["ours"].([]any)); n != len(licences.All().Ours) || n == 0 {
		t.Fatalf("%d parts of ours", n)
	}
	r.settings(`{"t":"licence","id":"ours/1"}`)
	if m := r.waitOn(got, func(m map[string]any) bool { return m["t"] == "licence" }); m["id"] != "ours/1" || m["text"] != licences.Text("ours/1") || m["text"] == "" {
		t.Fatalf("a licence answered %v", m)
	}
}
