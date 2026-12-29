package app

import (
	"time"

	"projectb/engine"
	"projectb/later"
	"projectb/passwords"
)

// The tests' apps wait for nothing after a start: their background jobs are asked for at once.
func init() { later.Wait = 0 }

// SetStallAfter makes an import's step end as failed after d with nothing new, for a test,
// and returns what puts it back.
func SetStallAfter(d time.Duration) func() {
	was := stallAfter
	stallAfter = d
	return func() { stallAfter = was }
}

// SetPasswordCheckHolds sets how long the device's check holds for Settings' Passwords, and
// returns what puts it back.
func SetPasswordCheckHolds(d time.Duration) func() {
	was := passwordCheckHolds
	passwordCheckHolds = d
	return func() { passwordCheckHolds = was }
}

// SetPasswordSettle sets how long a page a tab went on to has to show a sign-in again
// before the one sent is taken to have gone through, and returns what puts it back.
func SetPasswordSettle(d time.Duration) func() {
	was := passwords.Settle
	passwords.Settle = d
	return func() { passwords.Settle = was }
}

// SetComputerPatience sets how long a computer whose code was scanned is looked for, and
// returns what puts it back.
func SetComputerPatience(d time.Duration) func() {
	was := computerPatience
	computerPatience = d
	return func() { computerPatience = was }
}

// ScanPanel is what the scanner says of a code.
var ScanPanel = scanPanel

// Dialogs is the pages' questions waiting, as the shells get them.
func (a *App) Dialogs() any { return a.dialogs.list }

// SaveFailed tells of a copy of a document that wasn't saved, as a full disk can't be made here.
func (a *App) SaveFailed(tab engine.TabID, err error) { a.saveFailed(tab, err) }
