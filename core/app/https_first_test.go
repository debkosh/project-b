package app_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"projectb/engine"
)

// HTTPS first (docs/https-first.md), through the mock engine: a page's http link to a site
// with https lands on its https address; one with only http stops on the http notice,
// whose Continue to site loads it over http and keeps its host, which the site panel's
// Remove forgets; a try failed by this device's clock shows the clock's notice instead,
// and one failed by the site's certificate falls back; an http address typed in full loads
// as typed; with the warning off, a
// site with only http loads with no word; Clear browsing data's site data clears the list.
func TestHTTPSFirstTriesHTTPSAndAsksBeforeASiteWithOnlyHTTP(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	defer r.stop()
	r.visit("https://start.test/")
	var id engine.TabID
	r.main(func() { id = r.a.Tabs.ActiveID() })
	r.show(float64(id))
	kept := func() (hosts map[string]map[string]int64) {
		b, _ := os.ReadFile(filepath.Join(dir, "https.json"))
		json.Unmarshal(b, &hosts)
		return
	}
	host := func(ws map[string]int64, h string) bool { _, ok := ws[h]; return ok }

	r.e.Post(func() { r.e.Fire(1, id, "navigate", "http://secure.example.com/menu") })
	r.waitForTab(func(t map[string]any) bool {
		return t["url"] == "https://secure.example.com/menu" && t["loading"] == false && t["connection"] == "secure"
	})

	// A try whose certificate fails for this device's clock doesn't fall back: the clock's
	// notice shows, as it would for every site until the clock is right.
	r.e.Post(func() { r.e.Fire(1, id, "certificate", "clock-behind http://clock.example.com/menu") })
	r.waitForTab(func(t map[string]any) bool {
		n, _ := t["notice"].(map[string]any)
		return t["url"] == "https://clock.example.com/menu" && n != nil && n["kind"] == "clock"
	})
	// One that fails for the site's own certificate falls back as a site with no https does.
	r.e.Post(func() { r.e.Fire(1, id, "certificate", "expired http://expired.example.com/menu") })
	r.waitForTab(func(t map[string]any) bool {
		n, _ := t["notice"].(map[string]any)
		return t["url"] == "http://expired.example.com/menu" && n != nil && n["kind"] == "http"
	})

	r.e.Post(func() { r.e.Fire(1, id, "httpOnly", "http://old.example.com/menu") })
	tab := r.waitForTab(func(t map[string]any) bool {
		n, _ := t["notice"].(map[string]any)
		return t["url"] == "http://old.example.com/menu" && n != nil && n["kind"] == "http" && t["canGoBack"] == true
	})
	n := tab["notice"].(map[string]any)
	if n["title"] != "old.example.com doesn't support a secure connection" || fmt.Sprint(n["actions"]) != "[map[id:back primary:true title:Go back] map[id:proceed title:Continue to site]]" {
		t.Fatalf("notice %v", n)
	}
	r.shell(fmt.Sprintf(`{"t":"noticeAction","id":%d,"action":"proceed"}`, id))
	tab = r.waitForTab(func(t map[string]any) bool {
		return t["url"] == "http://old.example.com/menu" && t["loading"] == false && t["notice"] == nil && t["connection"] == "insecure" && t["httpAllowedUntil"] != nil
	})
	ws := tab["workspace"].(string)
	if !host(kept()[ws], "old.example.com") {
		t.Fatalf("Continue kept %v", kept())
	}
	r.shell(fmt.Sprintf(`{"t":"forgetHttpAllowed","tab":%d}`, id))
	r.waitForTab(func(t map[string]any) bool {
		return t["url"] == "http://old.example.com/menu" && t["httpAllowedUntil"] == nil
	})
	if host(kept()[ws], "old.example.com") {
		t.Fatalf("Remove left %v", kept())
	}

	r.shell(`{"t":"navigate","text":"http://typed.example.com/"}`)
	r.waitForTab(func(t map[string]any) bool {
		return t["url"] == "http://typed.example.com/" && t["loading"] == false && t["notice"] == nil && t["httpAllowedUntil"] != nil
	})

	r.e.Post(func() { r.a.Prefs.SetWarnHTTP(false) })
	r.e.Post(func() { r.e.Fire(1, id, "httpOnly", "http://quiet.example.com/") })
	r.waitForTab(func(t map[string]any) bool {
		return t["url"] == "http://quiet.example.com/" && t["loading"] == false && t["notice"] == nil && t["httpAllowedUntil"] != nil
	})
	if !host(kept()[ws], "quiet.example.com") || !host(kept()[ws], "typed.example.com") {
		t.Fatalf("kept %v", kept())
	}

	got, _ := r.openSettings()
	r.settings(`{"t":"clearData","since":"all","siteData":true}`)
	r.waitOn(got, func(m map[string]any) bool { return m["t"] == "dataCleared" })
	if len(kept()) != 0 {
		t.Fatalf("Clear browsing data left %v", kept())
	}
}
