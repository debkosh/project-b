//go:build darwin || (linux && !android)

package instance

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSecondCopyHandsOver(t *testing.T) {
	dir := t.TempDir()
	first, err := Claim(dir, Start{})
	if err != nil || first == nil {
		t.Fatalf("first copy: %v, %v", first, err)
	}
	got := make(chan Start, 1)
	first.Serve(func(s Start) { got <- s }, func() {}, nil)

	want := Start{URLs: []string{"https://example.com/", "https://example.org/"}, App: "a1b2"}
	second, err := Claim(dir, want)
	if err != nil || second != nil {
		t.Fatalf("second copy should hand over and quit: %v, %v", second, err)
	}
	select {
	case s := <-got:
		if !reflect.DeepEqual(s, want) {
			t.Fatalf("owner got %v, want %v", s, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the owner never got the URLs")
	}

	first.Close()
	third, err := Claim(dir, Start{})
	if err != nil || third == nil {
		t.Fatalf("after the owner closed, a new copy should own the folder: %v, %v", third, err)
	}
	third.Close()
}

func TestLongProfilePath(t *testing.T) {
	dir := t.TempDir() + "/" + strings.Repeat("a-long-folder-name/", 8)
	o, err := Claim(dir, Start{})
	if err != nil || o == nil {
		t.Fatalf("a %d-byte profile path: %v, %v", len(dir), o, err)
	}
	o.Close()
}

// A copy relaunching for an update asks the owner of a folder to quit: the owner answers
// with its process and quits. A folder nobody owns has no copy to ask.
func TestTheOwnerAnswersQuitWithItsProcessAndQuits(t *testing.T) {
	dir := t.TempDir()
	if pid, err := Quit(dir); pid != 0 || err != nil {
		t.Fatalf("a folder no copy has owned: %d, %v", pid, err)
	}
	o, err := Claim(dir, Start{})
	if err != nil || o == nil {
		t.Fatalf("claim: %v, %v", o, err)
	}
	quit := make(chan struct{})
	o.Serve(func(Start) { t.Error("a quit was handed over as URLs") }, func() { close(quit) }, nil)
	pid, err := Quit(dir)
	if err != nil || pid != os.Getpid() {
		t.Fatalf("the owner answered %d, %v", pid, err)
	}
	<-quit
	o.Close()
	if pid, err := Quit(dir); pid != 0 || err != nil {
		t.Fatalf("a folder whose owner has gone: %d, %v", pid, err)
	}
}

// A copy the Flatpak portal starts for an update, while the copy it replaces is quitting,
// waits for the folder rather than handing itself over; one whose owner never goes hands
// over once the wait is up.
func TestClaimAfterWaitsForTheOwnerToGo(t *testing.T) {
	dir := t.TempDir()
	old, err := Claim(dir, Start{})
	if err != nil || old == nil {
		t.Fatalf("the old copy: %v, %v", old, err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		old.Close()
	}()
	started := time.Now()
	next, err := ClaimAfter(dir, 10*time.Second)
	if err != nil || next == nil {
		t.Fatalf("the new copy should own the folder once the old one has gone: %v, %v", next, err)
	}
	if waited := time.Since(started); waited < 250*time.Millisecond {
		t.Fatalf("it owned the folder after %v, while the old copy still held it", waited)
	}

	got := make(chan Start, 1)
	next.Serve(func(s Start) { got <- s }, func() {}, nil)
	defer next.Close()
	if o, err := ClaimAfter(dir, 200*time.Millisecond); err != nil || o != nil {
		t.Fatalf("with the owner staying, it should hand over: %v, %v", o, err)
	}
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("the owner was never handed over to")
	}
}

// Before a relaunch for an update, a copy says what quitting it would lose, and goes on
// running. One that is slow to say mustn't hold the relaunch up.
func TestTheOwnerSaysWhatAQuitWouldLose(t *testing.T) {
	dir := t.TempDir()
	if l, err := LossOf(dir, time.Second); l != (Loss{}) || err != nil {
		t.Fatalf("a folder no copy has owned: %+v, %v", l, err)
	}
	o, err := Claim(dir, Start{})
	if err != nil || o == nil {
		t.Fatalf("claim: %v, %v", o, err)
	}
	defer o.Close()
	slow := make(chan bool, 1)
	slow <- false
	release := make(chan struct{})
	defer close(release)
	o.Serve(func(Start) { t.Error("the question was handed over as a start") }, func() { t.Error("it quit") }, func() Loss {
		if <-slow {
			<-release
		}
		return Loss{Pages: 2, Downloads: 1}
	})
	if l, err := LossOf(dir, 5*time.Second); l != (Loss{Pages: 2, Downloads: 1}) || err != nil {
		t.Fatalf("the owner answered %+v, %v", l, err)
	}
	slow <- true
	started := time.Now()
	if _, err := LossOf(dir, 200*time.Millisecond); err == nil || time.Since(started) > 2*time.Second {
		t.Fatalf("a slow owner: %v after %v", err, time.Since(started))
	}
}
