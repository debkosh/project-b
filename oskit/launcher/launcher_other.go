//go:build !darwin && !android

package launcher

import "errors"

// New returns no launchers: Linux's are to come.
func New(appID string, failed func(error)) Launchers { return none{failed} }

type none struct{ failed func(error) }

func (n none) Works() bool { return false }
func (n none) Set(e Entry) {
	n.failed(errors.New("this OS has none yet, so " + e.ID + " has no icon"))
}
func (n none) Remove(string)         {}
func (n none) OnOpened(func(string)) {}
