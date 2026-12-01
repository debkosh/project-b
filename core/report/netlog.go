package report

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// The net log is Chromium's account of every request, as net-export saves it: a JSON
// object with "constants", the names of its numbers, and "events", each with a time, a
// type, a phase and the source it belongs to: a request, a stream job, a socket, a QUIC
// session, a name lookup. A source names the others it used in its events' params, as a
// "source_dependency". The excerpt is the failed request's source and those it led to.

// Most is how many events an excerpt prints, and how many sources it follows.
const (
	mostEvents  = 400
	mostSources = 60
	mostParams  = 400
)

type netLog struct {
	Constants struct {
		LogEventTypes map[string]int `json:"logEventTypes"`
		LogSourceType map[string]int `json:"logSourceType"`
		LogEventPhase map[string]int `json:"logEventPhase"`
	} `json:"constants"`
	Events []netEvent `json:"events"`
}

type netEvent struct {
	Time   string          `json:"time"`
	Type   int             `json:"type"`
	Phase  int             `json:"phase"`
	Source netSource       `json:"source"`
	Params json.RawMessage `json:"params"`
}

type netSource struct {
	ID   int `json:"id"`
	Type int `json:"type"`
}

// Excerpt is the events of the newest request in the net log at path that went to one of
// urls, and of every source it led to, a line each in time order, the time in ms from the
// request's first event. "" with the reason when there is none.
func Excerpt(path string, urls []string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "(no net log: " + err.Error() + ")"
	}
	var l netLog
	if err := json.Unmarshal(b, &l); err != nil {
		return "(the net log doesn't read: " + err.Error() + ")"
	}
	return l.excerpt(urls)
}

func (l *netLog) excerpt(urls []string) string {
	eventName := invert(l.Constants.LogEventTypes)
	sourceName := invert(l.Constants.LogSourceType)
	phaseName := invert(l.Constants.LogEventPhase)
	want := map[string]bool{}
	for _, u := range urls {
		want[u] = true
	}
	// The request: the newest source of any kind whose own events name one of the urls.
	first := -1
	for i := len(l.Events) - 1; i >= 0 && first < 0; i-- {
		var p struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(l.Events[i].Params, &p) == nil && want[p.URL] && sourceName[l.Events[i].Source.Type] == "URL_REQUEST" {
			first = l.Events[i].Source.ID
		}
	}
	if first < 0 {
		return "(the net log has no request to this address; it may have been dropped as the log filled)"
	}
	// The sources it led to, and those that name it, following each link both ways.
	in := map[int]bool{first: true}
	links := map[int][]int{}
	for _, e := range l.Events {
		for _, d := range dependencies(e.Params) {
			links[e.Source.ID] = append(links[e.Source.ID], d)
			links[d] = append(links[d], e.Source.ID)
		}
	}
	queue := []int{first}
	for len(queue) > 0 && len(in) < mostSources {
		s := queue[0]
		queue = queue[1:]
		for _, d := range links[s] {
			if !in[d] && len(in) < mostSources {
				in[d] = true
				queue = append(queue, d)
			}
		}
	}
	var picked []netEvent
	for _, e := range l.Events {
		if in[e.Source.ID] {
			picked = append(picked, e)
		}
	}
	sort.SliceStable(picked, func(i, j int) bool { return ms(picked[i].Time) < ms(picked[j].Time) })
	var b strings.Builder
	start := ms(picked[0].Time)
	dropped := 0
	if len(picked) > mostEvents {
		dropped = len(picked) - mostEvents
		picked = picked[len(picked)-mostEvents:]
	}
	if dropped > 0 {
		fmt.Fprintf(&b, "(the first %d events left out)\n", dropped)
	}
	for _, e := range picked {
		phase := map[string]string{"PHASE_BEGIN": "begin", "PHASE_END": "end"}[phaseName[e.Phase]]
		fmt.Fprintf(&b, "%+9.1f ms  %s %d  %s", ms(e.Time)-start, name(sourceName, e.Source.Type), e.Source.ID, name(eventName, e.Type))
		if phase != "" {
			b.WriteString(" " + phase)
		}
		if p := strings.TrimSpace(string(e.Params)); p != "" && p != "null" && p != "{}" {
			if len(p) > mostParams {
				p = p[:mostParams] + "…"
			}
			b.WriteString("  " + p)
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// dependencies are the sources an event's params name: every {"id", "type"} under a key
// that ends in "source_dependency", at any depth.
func dependencies(params json.RawMessage) []int {
	if len(params) == 0 || params[0] != '{' {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(params, &m) != nil {
		return nil
	}
	var ids []int
	for k, v := range m {
		if strings.HasSuffix(k, "source_dependency") {
			var s netSource
			if json.Unmarshal(v, &s) == nil && s.ID != 0 {
				ids = append(ids, s.ID)
			}
			continue
		}
		ids = append(ids, dependencies(v)...)
	}
	return ids
}

func invert(m map[string]int) map[int]string {
	r := make(map[int]string, len(m))
	for k, v := range m {
		r[v] = k
	}
	return r
}

func name(names map[int]string, n int) string {
	if s, ok := names[n]; ok {
		return s
	}
	return strconv.Itoa(n)
}

// ms is an event's time, a string of milliseconds.
func ms(t string) float64 {
	f, _ := strconv.ParseFloat(t, 64)
	return f
}
