package downloads

import "time"

// now is the clock speeds are measured by; tests set their own.
var now = time.Now

// measured is when a running download's speed was last measured, and its bytes then.
type measured struct {
	at       time.Time
	received int64
}

// measure takes a running download's bytes now into its speed: over a second or more since
// the last measure, so the engine's steps, often less apart, don't make it jump, and smoothed
// the way a phone's notification smooths it, so one slow moment doesn't swing its time left.
// One paused or no longer running has none, and starts over when it runs again.
func (it *Item) measure(t time.Time) {
	if it.State != "progress" || it.Paused || it.Queued || it.WaitsFor != "" {
		it.Speed, it.heard = 0, measured{}
		return
	}
	if it.heard.at.IsZero() || it.Received < it.heard.received {
		it.Speed, it.heard = 0, measured{t, it.Received}
		return
	}
	dt := t.Sub(it.heard.at)
	if dt < time.Second {
		return
	}
	rate := float64(it.Received-it.heard.received) / dt.Seconds()
	if it.Speed > 0 {
		rate = 0.7*float64(it.Speed) + 0.3*rate
	}
	it.Speed, it.heard = int64(rate+0.5), measured{t, it.Received}
}
