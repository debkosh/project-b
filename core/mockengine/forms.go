package mockengine

import (
	"fmt"

	"projectb/engine"
)

// PageSent is a message the app sent to a frame's page script of World.
type PageSent struct {
	World         int
	To            engine.FormFrame
	Kind, Payload string
}

// SetPageScript keeps the page script the app gave for world. The mock runs no page, so
// nothing runs it: a test plays the page side with PageScriptMessage.
func (e *Engine) SetPageScript(world int, source string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pageScripts == nil {
		e.pageScripts = map[int]string{}
	}
	e.pageScripts[world] = source
}

// PageScript is the page script the app gave for world.
func (e *Engine) PageScript(world int) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pageScripts[world]
}

// PageScriptMessage plays a frame's page script of world telling the app something, with the
// frame as an engine would stamp it. The frame's document is the one a later SendPage
// reaches, in any world.
func (e *Engine) PageScriptMessage(world int, from engine.FormFrame, kind, payload string) {
	e.mu.Lock()
	if e.pageDocuments == nil {
		e.pageDocuments = map[string]string{}
	}
	e.pageDocuments[frameKey(from)] = from.Document
	e.mu.Unlock()
	e.listener.PageScriptMessage(world, from, kind, payload)
}

// FormLeft plays a frame going on to another page: its document is no more.
func (e *Engine) FormLeft(from engine.FormFrame) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.pageDocuments, frameKey(from))
}

// SendPage records a message for a frame's page script of world, when its document is
// still the one that last spoke from that frame.
func (e *Engine) SendPage(world int, to engine.FormFrame, kind, payload string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if to.Document == "" || e.pageDocuments[frameKey(to)] != to.Document {
		return false
	}
	e.pageSent = append(e.pageSent, PageSent{World: world, To: to, Kind: kind, Payload: payload})
	return true
}

// PagesSent are the messages the app sent to page scripts, in order.
func (e *Engine) PagesSent() []PageSent {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]PageSent(nil), e.pageSent...)
}

func frameKey(f engine.FormFrame) string {
	return fmt.Sprintf("%d\x00%s", f.Tab, f.Frame)
}
