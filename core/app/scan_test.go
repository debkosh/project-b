package app_test

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"projectb/app"
	"projectb/system"
	"time"
)

// computerCode is the code a computer's browser shows, as Chromium writes one
// (device/fido/cable/v2_handshake.cc): a CBOR map, seven bytes to 17 digits.
func computerCode(kind string) string {
	data := []byte{0xa6, 0, 0x58, 33}
	data = append(data, make([]byte, 33)...)
	data = append(data, 1, 0x50)
	data = append(data, make([]byte, 16)...)
	data = append(data, 2, 2, 3, 0x1a, 0x69, 0x42, 0, 0, 4, 0xf4, 5, 0x62, kind[0], kind[1])
	widths := []int{0, 3, 5, 8, 10, 13, 15, 17}
	var out strings.Builder
	out.WriteString("FIDO:/")
	for len(data) > 0 {
		n := min(7, len(data))
		var b [8]byte
		copy(b[:], data[:n])
		fmt.Fprintf(&out, "%0*d", widths[n], binary.LittleEndian.Uint64(b[:]))
		data = data[n:]
	}
	return out.String()
}

// What the scanner says of each kind of code, and what its buttons do. A page's address
// that could run or read here is text, and no panel draws a password.
func TestWhatTheScannerSaysOfACode(t *testing.T) {
	for _, c := range []struct {
		text, icon, title, detail, action, other string
	}{
		{"https://example.com/menu/today?table=12", "link", "example.com", "https://example.com/menu/today?table=12", "open", "copy"},
		{" HTTP://EXAMPLE.com:8080/a\n", "link", "EXAMPLE.com:8080", "HTTP://EXAMPLE.com:8080/a", "open", "copy"},
		{computerCode("ga"), "passkey", "Passkey sign-in", "A computer wants one of your passkeys.", "passkey", ""},
		{computerCode("mc"), "passkey", "New passkey", "A computer wants to save a passkey on this phone.", "passkey", ""},
		{"FIDO:/12", "text", "Text", "FIDO:/12", "copy", "search"},
		{"FIDO:/", "text", "Text", "FIDO:/", "copy", "search"},
		{`WIFI:T:WPA;S:Home\;Attic;P:pa\:ss;;`, "wifi", "Home;Attic", "Wi-Fi network", "wifi", "copy"},
		{"WIFI:S:Cafe;T:nopass;;", "wifi", "Cafe", "Wi-Fi network", "wifi", ""},
		{"WIFI:T:WPA;P:x;;", "text", "Text", "WIFI:T:WPA;P:x;;", "copy", "search"},
		{"upi://pay?pa=asha@example&am=120", "app", "Opens in another app", "upi://pay?pa=asha@example&am=120", "app", "copy"},
		{"tel:+911234567890", "phone", "+911234567890", "Phone number", "app", "copy"},
		{"tel:call-me-now", "app", "Opens in another app", "tel:call-me-now", "app", "copy"},
		{"sms:+911234567890", "app", "Opens in another app", "sms:+911234567890", "app", "copy"},
		{"project-b://sync?server=a", "app", "Project B link", "project-b://sync?server=a", "app", "copy"},
		{"javascript:alert(1)", "text", "Text", "javascript:alert(1)", "copy", "search"},
		{"data:text/html,hi", "text", "Text", "data:text/html,hi", "copy", "search"},
		{"file:///sdcard/a", "text", "Text", "file:///sdcard/a", "copy", "search"},
		{"content://com.example/1", "text", "Text", "content://com.example/1", "copy", "search"},
		{"chrome://settings", "text", "Text", "chrome://settings", "copy", "search"},
		{"https://", "text", "Text", "https://", "copy", "search"},
		{"Locker 14, second floor. Code: 4471.", "text", "Text", "Locker 14, second floor. Code: 4471.", "copy", "search"},
		{"note:milk", "text", "Text", "note:milk", "copy", "search"},
	} {
		p := app.ScanPanel(c.text)
		if p.Icon != c.icon || p.Title != c.title || p.Detail != c.detail || p.Action != c.action || p.OtherAction != c.other {
			t.Errorf("%q: %+v", c.text, p)
		}
		if strings.Contains(p.Title+p.Detail+p.Button+p.Other, "pa:ss") {
			t.Errorf("%q: the password is drawn", c.text)
		}
	}
	home := app.ScanPanel(`WIFI:T:WPA;S:Home\;Attic;P:pa\:ss;H:true;;`)
	if *home.WiFi != (system.WiFi{Name: "Home;Attic", Password: "pa:ss", Security: "wpa", Hidden: true}) || home.Copy != "pa:ss" || !home.Secret {
		t.Errorf("a network = %+v %+v", home, home.WiFi)
	}
	if w := app.ScanPanel("wifi:S:New;T:SAE;P:secret88;;").WiFi; w.Security != "sae" {
		t.Errorf("WPA3's security = %q", w.Security)
	}
	if w := app.ScanPanel("WIFI:S:Cafe;T:nopass;;").WiFi; w.Security != "" {
		t.Errorf("an open network's security = %q", w.Security)
	}
	long := app.ScanPanel("https://example.com/" + strings.Repeat("a", 200) + "/end")
	if n := len([]rune(long.Detail)); n != 96 || !strings.HasPrefix(long.Detail, "https://example.com/a") || !strings.HasSuffix(long.Detail, "/end") || long.Copy == long.Detail {
		t.Errorf("a long address = %d %q", n, long.Detail)
	}
}

// The scanner's press opens an address or a search in a new tab, hands another app its link,
// and says when none takes it.
func TestWhatAScannedCodeDoes(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	scan := func(text string, other bool) {
		r.sys.SetScanner(text)
		r.shell(`{"t":"run","text":"scan.code"}`)
		for r.sys.ScanPanel() == nil {
			time.Sleep(5 * time.Millisecond)
		}
		r.sys.PressScan(other)
	}
	scan("https://b.test/menu", false)
	r.waitForTab(func(t map[string]any) bool { return t["url"] == "https://b.test/menu" })
	scan("a locker code", true)
	r.waitForTab(func(t map[string]any) bool { return strings.Contains(t["url"].(string), "locker") })
	scan("upi://pay?pa=asha@example", false)
	deadline := time.Now().Add(5 * time.Second)
	for len(r.sys.Handed()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := r.sys.Handed(); len(got) != 1 || got[0] != "upi://pay?pa=asha@example" {
		t.Fatalf("handed to another app: %v", got)
	}
	r.sys.NoApps(true)
	scan("nothing://here", false)
	d, _ := r.passkey("noApp")
	if d["sheet"] != true {
		t.Fatalf("the card = %v", d)
	}
	r.passkeyAnswer(d["id"], "cancel", "")
	r.dialogs(func(l []any) bool { return len(l) == 0 })
}

// scanComputer scans a computer's code and presses its button.
func (r *rig) scanComputer(kind string) {
	r.t.Helper()
	r.sys.SetScanner(computerCode(kind))
	r.shell(`{"t":"run","text":"scan.code"}`)
	for r.sys.ScanPanel() == nil {
		time.Sleep(5 * time.Millisecond)
	}
	r.sys.PressScan(false)
}

// A computer signs in with a passkey made here: one sheet, of no tab, goes from the scan to
// the end, names the site, and waits for Done whatever the engine says after.
func TestAComputerSignsInByItsCode(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	made := r.save("asha")

	r.scanComputer("ga")
	d, p := r.passkey("connecting")
	words(t, d, "Connecting to your computer", "Keep your phone near it.", "", "Cancel")
	if d["tab"] != float64(0) || d["sheet"] != true || p["busy"] != true {
		t.Fatalf("the sheet = %v", d)
	}
	if r.e.ComputerCode() != computerCode("ga") {
		t.Fatalf("the engine answers %q", r.e.ComputerCode())
	}
	r.e.Fire(1, 0, "computer", "get site=example.com allow="+made["credentialId"])
	own, p := r.passkey("own")
	words(t, own, "Sign in to example.com on your computer", "", "", "Cancel")
	if own["id"] != d["id"] || own["host"] != "example.com" || own["sheet"] != true || len(p["accounts"].([]any)) != 1 || p["other"] != nil {
		t.Fatalf("the accounts = %v", own)
	}
	r.passkeyAnswer(d["id"], "account", "0")
	r.answerTo("signed")
	d, _ = r.passkey("used")
	words(t, d, "Passkey used", "Finish on your computer.", "Done", "")
	r.e.Fire(1, 0, "computer", "away")
	r.e.Settle()
	// Done, and not Scan again, which the sheet would have had for a computer that went.
	r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":true}`, d["id"]))
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	if r.sys.ScanPanel() != nil {
		t.Fatal("Done opened the scanner")
	}
}

// A computer saves a passkey here, which is marked as one a QR code works for.
func TestAComputerSavesAPasskeyByItsCode(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.scanComputer("mc")
	r.passkey("connecting")
	r.e.Fire(1, 0, "computer", "create site=example.com")
	d, _ := r.passkey("save")
	words(t, d, "Create a passkey", "Save a passkey for example.com in Project B?", "Save", "Cancel")
	r.passkeyAnswer(d["id"], "own", "")
	r.answerTo("made")
	d, _ = r.passkey("saved")
	words(t, d, "Passkey saved", "Finish on your computer.", "Done", "")
	rows, err := r.a.Passkeys.List(t.Context(), true, "example.com", nil)
	if err != nil || len(rows) != 1 || !rows[0].ByCode {
		t.Fatalf("saved %+v, %v", rows, err)
	}
}

// How a computer's request goes wrong, and what the sheet's button then does.
func TestAComputersRequestThatFails(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	for reason, title := range map[string]string{"away": "Couldn't reach your computer", "offline": "Couldn't connect"} {
		r.scanComputer("ga")
		r.passkey("connecting")
		r.e.Fire(1, 0, "computer", reason)
		d, p := r.passkey(reason)
		if d["title"] != title || d["ok"] != "Scan again" || d["cancel"] != "Close" || p["primary"] != "scan" {
			t.Fatalf("%s: %v", reason, d)
		}
		r.passkeyAnswer(d["id"], "scan", "")
		r.dialogs(func(l []any) bool { return len(l) == 0 })
		deadline := time.Now().Add(5 * time.Second)
		for r.sys.ScanPanel() == nil {
			if time.Now().After(deadline) {
				t.Fatalf("%s: Scan again opened no scanner", reason)
			}
			time.Sleep(5 * time.Millisecond)
		}
		r.sys.PressScan(false)
		d, _ = r.passkey("connecting")
		r.passkeyAnswer(d["id"], "cancel", "")
		r.dialogs(func(l []any) bool { return len(l) == 0 })
	}

	// No passkey for the site: the computer hears so at once.
	r.scanComputer("ga")
	r.passkey("connecting")
	r.e.Fire(1, 0, "computer", "get site=other.example")
	d, _ := r.passkey("none")
	words(t, d, "No passkey for this site", "Project B has no passkey saved for other.example. On your computer, sign in another way.", "", "Close")
	if a := r.answerTo("ownFailed"); a.Text != "none" {
		t.Fatalf("the computer heard %q", a.Text)
	}
	r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":false}`, d["id"]))
	r.dialogs(func(l []any) bool { return len(l) == 0 })

	// Cancel, and the engine hears it.
	r.scanComputer("mc")
	d, _ = r.passkey("connecting")
	r.passkeyAnswer(d["id"], "cancel", "")
	r.answerTo("cancel")
	r.dialogs(func(l []any) bool { return len(l) == 0 })

	// Bluetooth refused: its settings. Left off: nothing more.
	r.sys.SetBluetooth(system.BluetoothRefused)
	r.scanComputer("ga")
	d, _ = r.passkey("noBluetooth")
	if d["ok"] != "Open settings" {
		t.Fatalf("no Bluetooth: %v", d)
	}
	r.passkeyAnswer(d["id"], "bluetoothSettings", "")
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	r.sys.SetBluetooth(system.BluetoothOff)
	r.scanComputer("ga")
	r.e.Settle()
	// A device with none says so.
	r.sys.SetBluetooth(system.BluetoothNone)
	r.scanComputer("ga")
	d, _ = r.passkey("bluetoothNone")
	r.passkeyAnswer(d["id"], "cancel", "")
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	// The next scan's sheet is the only one.
	r.sys.SetBluetooth(system.BluetoothOn)
	r.scanComputer("ga")
	r.passkey("connecting")
}

// A computer that goes while the OS checks the person takes the check back, and the sheet
// says it went. The person's no to the check ends it with no card.
func TestAComputerThatGoesDuringTheCheck(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.sys.HoldChecks(true)
	ask := func(checks int) {
		t.Helper()
		r.scanComputer("mc")
		r.passkey("connecting")
		r.e.Fire(1, 0, "computer", "create")
		d, _ := r.passkey("save")
		r.passkeyAnswer(d["id"], "own", "")
		for len(r.sys.Checks()) < checks {
			time.Sleep(5 * time.Millisecond)
		}
	}
	ask(1)
	r.e.Fire(1, 0, "computer", "away")
	d, _ := r.passkey("away")
	for r.sys.CancelledChecks() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	r.passkeyAnswer(d["id"], "cancel", "")
	r.dialogs(func(l []any) bool { return len(l) == 0 })

	// The check taken back is still first in the mock's line.
	ask(2)
	r.sys.AnswerCheck(system.Denied)
	r.sys.AnswerCheck(system.Denied)
	if a := r.answerTo("ownFailed"); a.Text != "denied" {
		t.Fatalf("the computer heard %q", a.Text)
	}
	r.e.Settle()
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	if n, _ := r.a.Passkeys.Total(); n != 0 {
		t.Fatalf("%d passkeys made", n)
	}
}

// A computer that never answers is given up on, and the engine told.
func TestAComputerThatNeverAnswers(t *testing.T) {
	defer app.SetComputerPatience(50 * time.Millisecond)()
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.scanComputer("ga")
	r.passkey("away")
	r.answerTo("cancel")
}
