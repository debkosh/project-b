package app

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"projectb/sites"
	"projectb/system"
	"projectb/timeline"
	"projectb/tones"
)

// The QR scanner (docs/passkeys.md, The scanner): it reads a code of any kind, and its panel
// says what the code holds, with one big button that does it. Nothing happens before the
// press.

// scan opens the scanner.
func (a *App) scan() {
	look, _ := json.Marshal(map[string]any{"theme": a.Prefs.Theme(), "tones": tones.Of(a.Window.Color())})
	a.System.ScanCodes(string(look), scanPanel, func(text, action string) {
		text = strings.TrimSpace(text)
		switch action {
		case "open":
			a.Tabs.Open(text)
		case "search":
			a.Tabs.Open(a.Tabs.SearchURL(text))
		case "app":
			a.openScanned(text)
		case "passkey":
			a.dialogs.passkeys.signInOnComputer(text)
		}
	})
}

// openScanned hands a code's link to the app it is for, as a page's pressed link
// (openOutside), with no page to fall back in: a new tab has what the link gives for a
// phone without the app, and a card says when there is nothing.
func (a *App) openScanned(link string) {
	if isAppLink(link) {
		a.OpenAppLink(a.Tabs.Front(), link)
		return
	}
	a.openOutsideOr(link, func(web string) { a.Tabs.Open(web) }, func() { a.dialogs.passkeys.tell("noApp") })
}

// scanPanel words the panel of a code that holds text.
func scanPanel(text string) system.ScanPanel {
	text = strings.TrimSpace(text)
	timeline.Infof("scan: read a code of %d characters", len(text))
	if create, ok := computerCode(text); ok {
		if create {
			return system.ScanPanel{Icon: "passkey", Title: "New passkey", Detail: "A computer wants to save a passkey on this phone.", Button: "Save a passkey", Action: "passkey"}
		}
		return system.ScanPanel{Icon: "passkey", Title: "Passkey sign-in", Detail: "A computer wants one of your passkeys.", Button: "Sign in on your computer", Action: "passkey"}
	}
	if w, ok := wifiCode(text); ok {
		p := system.ScanPanel{Icon: "wifi", Title: w.Name, Detail: "Wi-Fi network", Button: "Join network", Action: "wifi", WiFi: &w}
		if w.Password != "" {
			p.Other, p.OtherAction, p.Copy, p.Secret = "Copy password", "copy", w.Password, true
		}
		return p
	}
	if !strings.ContainsAny(text, " \t\r\n") {
		u, err := url.Parse(text)
		if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" {
			return system.ScanPanel{Icon: "link", Title: sites.Name(u.Host), Detail: middle(text, 96), Button: "Open", Action: "open", Other: "Copy link", OtherAction: "copy", Copy: text}
		}
		if err == nil && u.Scheme == "tel" && u.Opaque != "" && strings.Trim(u.Opaque, "+0123456789-.()*#") == "" {
			return system.ScanPanel{Icon: "phone", Title: u.Opaque, Detail: "Phone number", Button: "Call", Action: "app", Other: "Copy", OtherAction: "copy", Copy: u.Opaque, Link: text}
		}
		if err == nil && forAnotherApp(u) {
			p := system.ScanPanel{Icon: "app", Title: "Opens in another app", Detail: middle(text, 96), Button: "Open app", Action: "app", Other: "Copy", OtherAction: "copy", Copy: text, Link: text}
			if isAppLink(text) {
				p.Title, p.Button, p.Link = "Project B link", "Open", ""
			}
			return p
		}
	}
	return system.ScanPanel{Icon: "text", Title: "Text", Detail: text, Button: "Copy", Action: "copy", Copy: text, Other: "Search", OtherAction: "search"}
}

// forAnotherApp is whether a link is one the OS has an app for: the schemes that have no
// "//", and any other written with it. What a page's address could run or read here, a
// script, data, a file or one of the app's own pages, is text.
func forAnotherApp(u *url.URL) bool {
	switch u.Scheme {
	case "tel", "mailto", "sms", "smsto", "mms", "mmsto", "geo":
		return u.Opaque != ""
	case "", "http", "https", "javascript", "vbscript", "data", "file", "content", "blob", "filesystem", "about", "view-source", "chrome", "devtools", "fido":
		return false
	}
	return u.Host != "" || strings.HasPrefix(u.String(), u.Scheme+"://")
}

// middle is text cut in its middle to at most max characters, so an address keeps its site.
func middle(text string, max int) string {
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	tail := max / 4
	return string(r[:max-tail-1]) + "…" + string(r[len(r)-tail:])
}

// computerCode is whether text is the code a computer's browser shows for a passkey on a
// phone, FIDO:/ and digits, and whether it says the computer wants a new one. The engine
// reads the code itself (answer_computer); this is for the panel's words alone.
func computerCode(text string) (create, ok bool) {
	const prefix = "FIDO:/"
	if len(text) <= len(prefix) || !strings.EqualFold(text[:len(prefix)], prefix) {
		return false, false
	}
	// Seven bytes are 17 digits, and the rest fewer; the bytes are a CBOR map, whose key 5
	// is the request's kind, "ga" or "mc".
	var data []byte
	widths := map[int]int{3: 1, 5: 2, 8: 3, 10: 4, 13: 5, 15: 6, 17: 7}
	for digits := text[len(prefix):]; digits != ""; {
		chunk := digits[:min(17, len(digits))]
		digits = digits[len(chunk):]
		n, whole := widths[len(chunk)]
		v, err := strconv.ParseUint(chunk, 10, 64)
		if !whole || err != nil || v>>(8*n) != 0 {
			return false, false
		}
		data = append(data, binary.LittleEndian.AppendUint64(nil, v)[:n]...)
	}
	return bytes.Contains(data, []byte{5, 0x62, 'm', 'c'}), true
}

// wifiCode reads a Wi-Fi network's code: WIFI:T:WPA;S:name;P:password;H:true;; with a
// backslash before any of \;,:" in a value.
func wifiCode(text string) (system.WiFi, bool) {
	const prefix = "WIFI:"
	if len(text) <= len(prefix) || !strings.EqualFold(text[:len(prefix)], prefix) {
		return system.WiFi{}, false
	}
	var w system.WiFi
	var field strings.Builder
	security := ""
	end := func() {
		key, value, _ := strings.Cut(field.String(), ":")
		field.Reset()
		switch strings.ToUpper(key) {
		case "S":
			w.Name = value
		case "P":
			w.Password = value
		case "T":
			security = strings.ToUpper(value)
		case "H":
			w.Hidden = strings.EqualFold(value, "true")
		}
	}
	escaped := false
	for _, r := range text[len(prefix):] {
		switch {
		case escaped:
			field.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case r == ';':
			end()
		default:
			field.WriteRune(r)
		}
	}
	end()
	switch security {
	case "SAE":
		w.Security = "sae"
	case "", "NOPASS":
		if w.Password != "" {
			w.Security = "wpa"
		}
	default:
		w.Security = "wpa"
	}
	return w, w.Name != ""
}
