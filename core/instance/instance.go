// Package instance keeps one copy of the app per profile folder. The first copy to start
// on a folder owns it for as long as it runs. A copy started on a folder another one owns
// hands its request over to the owner and quits, before it writes anything there. A copy
// relaunching for an update asks the owner of each folder to quit.
package instance

// Start is what a copy was started for: the URLs it was given, possibly none, or the
// installed app it names by its id.
type Start struct {
	URLs []string `json:"urls"`
	App  string   `json:"app,omitempty"`
}

// request is what another copy sends the owner, as one line of JSON: what a second copy was
// started for, or with Quit, that the owner should quit, as a copy relaunching for an update
// asks.
type request struct {
	Start
	Quit bool `json:"quit,omitempty"`
	// Loss asks what a quit would lose, before a Quit.
	Loss bool `json:"loss,omitempty"`
}

// Loss is what quitting a copy would lose: its pages with unsaved work, and its downloads
// not done.
type Loss struct {
	Pages     int `json:"pages"`
	Downloads int `json:"downloads"`
}

// reply is the owner's answer to Quit, before it quits: its process, so the asking copy
// can wait for it to end.
type reply struct {
	PID  int  `json:"pid"`
	Loss Loss `json:"loss"`
}
