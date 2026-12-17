package app

import (
	"time"

	"projectb/engine"
	"projectb/system"
)

// A computer's request for one of our passkeys (docs/passkeys.md, A computer's QR code,
// scanned on Android): the person scanned the code the computer's browser shows. The engine
// reaches the computer and then says what it asks in the steps of a page's request ours can
// answer, so the cards are those of passkeys_own.go. Its dialog belongs to no tab, and the
// shells draw it as one bottom sheet from the scan to the end, over whichever tab shows. Go
// opens the dialog and closes it; the engine's word of the end only changes what it says.

// computerPatience is how long the sheet looks for the computer before it says it can't be
// reached.
var computerPatience = time.Minute

// signInOnComputer answers the code text, which the person read off a computer's screen.
func (k *passkeyCards) signInOnComputer(text string) {
	k.p.a.System.AskBluetooth(func(b system.Bluetooth) {
		switch b {
		case system.BluetoothRefused:
			k.tell("noBluetooth")
		case system.BluetoothNone:
			k.tell("bluetoothNone")
		case system.BluetoothOn:
			id, o := k.sheet()
			k.show(id, "connecting", o)
			k.p.e.AnswerComputer(id, text)
			time.AfterFunc(computerPatience, func() {
				k.p.e.Post(func() {
					if k.own[id] == o && k.stepOf(id) == "connecting" {
						k.p.e.AnswerPasskey(id, "cancel", "")
						k.computerEnded(id, "away")
					}
				})
			})
		}
		// Bluetooth left off is the person's no: there is nothing more to say.
	})
}

// sheet starts a dialog of no tab, in place of the last one. Its id is Go's, below zero, as
// the engine's are above.
func (k *passkeyCards) sheet() (engine.DialogID, *ownPasskey) {
	if last := k.computer; k.own[last] != nil {
		k.p.e.AnswerPasskey(last, "cancel", "")
		k.p.drop(last)
	}
	k.computer--
	k.waiting[k.computer] = pageDialog{ID: k.computer, Kind: "passkey", Sheet: true}
	o := k.ownOf(k.computer)
	o.computer = true
	return k.computer, o
}

// tell shows a sheet that only says something, as that the app can't use Bluetooth.
func (k *passkeyCards) tell(step string) {
	id, o := k.sheet()
	k.show(id, step, o)
}

// asked is what the computer wants: the engine's first key step, which names the site.
func (k *passkeyCards) asked(id engine.DialogID, site string) {
	if d, ok := k.waiting[id]; ok {
		d.Host = site
		k.waiting[id] = d
	}
	for i := range k.p.list {
		if k.p.list[i].ID == id {
			k.p.list[i].Host = site
		}
	}
}

// computerEnded is the engine's word that it lost the computer, or never reached it. What
// waited for the person goes, and the sheet says why, unless it already shows an end.
func (k *passkeyCards) computerEnded(id engine.DialogID, reason string) {
	o := k.own[id]
	if o == nil || computerEnds[k.stepOf(id)] {
		return
	}
	k.closed(id)
	o = k.ownOf(id)
	o.computer = true
	if reason != "offline" {
		reason = "away"
	}
	k.show(id, reason, o)
}

// computerEnds are the steps after which nothing the engine says changes the sheet.
var computerEnds = map[string]bool{"used": true, "saved": true, "none": true, "away": true, "offline": true, "ownError": true, "noBluetooth": true, "bluetoothNone": true, "noApp": true}

// computerAnswer takes what the person did at a computer's request, where that differs
// from a page's: it has no page that would close the dialog, so Go does.
func (k *passkeyCards) computerAnswer(id engine.DialogID, o *ownPasskey, step, action string) bool {
	switch {
	case action == "scan":
		k.p.drop(id)
		k.p.a.scan()
	case action == "bluetoothSettings":
		k.p.drop(id)
		k.p.a.System.OpenMediaSettings("")
	case step == "ownError":
		k.p.e.AnswerPasskey(id, "ownFailed", o.failed)
		k.p.drop(id)
	case action == "cancel":
		if !computerEnds[step] {
			k.p.e.AnswerPasskey(id, "cancel", "")
		}
		k.p.drop(id)
	default:
		return false
	}
	return true
}

// computerDialog words the sheet's steps that a page's request has none of, and says
// whether step is one.
func computerDialog(p *pageDialog, step, site string) bool {
	s := p.Passkey
	again := func(title, words string) {
		p.Title, p.Message, p.OK, p.Cancel, s.Primary = title, words, "Scan again", "Close", "scan"
	}
	switch step {
	case "connecting":
		p.Title, p.Message, s.Busy = "Connecting to your computer", "Keep your phone near it.", true
	case "used":
		p.Title, p.Message, p.OK, p.Cancel, s.Primary = "Passkey used", "Finish on your computer.", "Done", "", "cancel"
	case "saved":
		p.Title, p.Message, p.OK, p.Cancel, s.Primary = "Passkey saved", "Finish on your computer.", "Done", "", "cancel"
	case "none":
		p.Title, p.Message, p.Cancel = "No passkey for this site", "Project B has no passkey saved for "+site+". On your computer, sign in another way.", "Close"
	case "away":
		again("Couldn't reach your computer", "Turn on Bluetooth on your computer and keep your phone near it. Then scan a new code.")
	case "offline":
		again("Couldn't connect", "Check that your phone is online, then scan a new code.")
	case "noBluetooth":
		p.Title, p.Message = "Project B can't use Bluetooth", "Your computer finds your phone over Bluetooth. Allow Nearby devices for Project B in Android's settings."
		p.OK, p.Cancel, s.Primary = "Open settings", "Close", "bluetoothSettings"
	case "bluetoothNone":
		p.Title, p.Message, p.Cancel = "This phone has no Bluetooth", "Your computer needs it to find your phone. On your computer, sign in another way.", "Close"
	case "noApp":
		p.Title, p.Message, p.Cancel = "No app here opens this", "The code's link is for an app this phone doesn't have.", "Close"
	default:
		return false
	}
	return true
}
