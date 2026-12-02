package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"projectb/engine"
)

func TestAFailedLoadSaysEveryPartItKnows(t *testing.T) {
	f := Failure{
		URL: "https://x.test/search?q=a", Why: engine.FailOther, Code: "ERR_QUIC_PROTOCOL_ERROR",
		At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		Detail: engine.LoadDetail{Code: -356, Chain: []string{"http://x.test/search?q=a", "https://x.test/search?q=a"},
			Connection: "h3", Socket: "192.0.2.7:443", DNSError: "ERR_NAME_NOT_RESOLVED", DNSSecure: true,
			Steps: []engine.LoadStep{{Name: "connect", Ms: 31}}},
	}
	got := f.Text("Automatic, cloudflare-dns.com")
	for _, want := range []string{
		"https://x.test/search?q=a", // the whole address: the person chooses whom to send it to
		"ERR_QUIC_PROTOCOL_ERROR (-356)",
		"http://x.test/search?q=a\n             -> https://x.test/search?q=a",
		"h3, HTTP/3 over QUIC",
		"192.0.2.7:443",
		"ERR_NAME_NOT_RESOLVED, from secure DNS",
		"Automatic, cloudflare-dns.com",
		"31.0 ms  connect",
		"2026-12-01 10:00:00.000 UTC",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the text lacks %q:\n%s", want, got)
		}
	}
}

func TestTheKeeperHoldsEachTabsLastAndTheNewestFew(t *testing.T) {
	k := NewKeeper()
	k.Failed(Failure{Tab: 1, URL: "https://a.test/"}) // nothing showed instead: not kept
	for i := 0; i < 7; i++ {
		k.Failed(Failure{Tab: engine.TabID(i % 2), Code: "ERR_" + string(rune('A'+i))})
	}
	if f, _ := k.Of(1); f.Code != "ERR_F" {
		t.Errorf("tab 1's last is %q", f.Code)
	}
	if n := k.Newest(); len(n) != recent || n[0].Code != "ERR_C" || n[recent-1].Code != "ERR_G" {
		t.Errorf("newest = %v", n)
	}
}

// A net log as net-export writes one: a QUIC session fails the request, the job behind it
// tried QUIC and TCP, and another request to another site is left out.
const quicFailure = `{"constants": {
  "logEventTypes": {"REQUEST_ALIVE": 1, "URL_REQUEST_START_JOB": 2, "HTTP_STREAM_REQUEST_BOUND_TO_JOB": 3,
    "HTTP_STREAM_JOB": 4, "QUIC_SESSION": 5, "QUIC_SESSION_CLOSED": 6, "HOST_RESOLVER_MANAGER_REQUEST": 7},
  "logSourceType": {"URL_REQUEST": 1, "HTTP_STREAM_JOB": 2, "QUIC_SESSION": 3, "HOST_RESOLVER_IMPL_REQUEST": 4},
  "logEventPhase": {"PHASE_BEGIN": 1, "PHASE_END": 2, "PHASE_NONE": 0}},
 "events": [
  {"time": "1000", "type": 1, "phase": 1, "source": {"id": 9, "type": 1}, "params": {"url": "https://other.test/"}},
  {"time": "1000", "type": 1, "phase": 1, "source": {"id": 10, "type": 1}},
  {"time": "1001", "type": 2, "phase": 1, "source": {"id": 10, "type": 1}, "params": {"method": "GET", "url": "https://x.test/"}},
  {"time": "1002", "type": 3, "phase": 0, "source": {"id": 10, "type": 1}, "params": {"source_dependency": {"id": 11, "type": 2}}},
  {"time": "1003", "type": 4, "phase": 1, "source": {"id": 11, "type": 2}, "params": {"using_quic": true}},
  {"time": "1004", "type": 7, "phase": 1, "source": {"id": 13, "type": 4}, "params": {"host": "x.test", "source_dependency": {"id": 11, "type": 2}}},
  {"time": "1010", "type": 5, "phase": 1, "source": {"id": 12, "type": 3}, "params": {"host": "x.test", "net_log": {"source_dependency": {"id": 11, "type": 2}}}},
  {"time": "1200", "type": 6, "phase": 0, "source": {"id": 12, "type": 3}, "params": {"quic_error": "QUIC_HANDSHAKE_FAILED"}},
  {"time": "1212", "type": 1, "phase": 2, "source": {"id": 10, "type": 1}, "params": {"net_error": -356}},
  {"time": "1300", "type": 1, "phase": 2, "source": {"id": 9, "type": 1}}
 ]}`

func TestTheExcerptFollowsTheFailedRequestToTheSourcesItUsed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "netlog.json")
	if err := os.WriteFile(path, []byte(quicFailure), 0o600); err != nil {
		t.Fatal(err)
	}
	got := Excerpt(path, []string{"http://x.test/", "https://x.test/"})
	for _, want := range []string{
		"+0.0 ms  URL_REQUEST 10  REQUEST_ALIVE begin",
		"HTTP_STREAM_JOB 11  HTTP_STREAM_JOB begin",
		"HOST_RESOLVER_IMPL_REQUEST 13",
		"QUIC_SESSION 12  QUIC_SESSION_CLOSED",
		"QUIC_HANDSHAKE_FAILED",
		"+212.0 ms  URL_REQUEST 10  REQUEST_ALIVE end",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the excerpt lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "other.test") || strings.Contains(got, "URL_REQUEST 9") {
		t.Errorf("the excerpt has another request:\n%s", got)
	}
	if got := Excerpt(path, []string{"https/nowhere.test/"}); !strings.Contains(got, "no request to this address") {
		t.Errorf("no request: %s", got)
	}
}
