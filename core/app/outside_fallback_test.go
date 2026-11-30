package app

import "testing"

// An intent: link's fallback is its browser_fallback_url when that is a web address, else the
// app it names; a link that isn't intent: has none, and a fallback that isn't the web's, or a
// package that isn't one, is no fallback.
func TestOutsideFallback(t *testing.T) {
	for _, c := range []struct{ link, web, app string }{
		{"intent://maps.google.com/maps?daddr=Pune#Intent;scheme=https;package=com.google.android.apps.maps;S.browser_fallback_url=https%3A%2F%2Fwww.google.com%2Fmaps%2Fdir%2F%3Fdestination%3DPune;end",
			"https://www.google.com/maps/dir/?destination=Pune", ""},
		{"intent://scan/#Intent;scheme=zxing;package=com.google.zxing.client.android;end", "", "com.google.zxing.client.android"},
		{"INTENT://x#Intent;scheme=x;S.browser_fallback_url=javascript%3Aalert(1);package=a.b;end", "", "a.b"},
		{"intent://x#Intent;scheme=x;S.browser_fallback_url=file%3A%2F%2F%2Fetc;end", "", ""},
		{"intent://x#Intent;scheme=x;package=..;end", "", ""},
		{"intent://x#Intent;scheme=x;package=a.b%3Bc;end", "", ""},
		{"tel:+911234", "", ""},
		{"mailto:a@b.test", "", ""},
	} {
		if web, app := outsideFallback(c.link); web != c.web || app != c.app {
			t.Errorf("%s: %q %q, want %q %q", c.link, web, app, c.web, c.app)
		}
	}
}
