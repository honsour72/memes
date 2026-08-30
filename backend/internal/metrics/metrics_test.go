package metrics

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestRegistryWritePrometheus(t *testing.T) {
	reg := NewRegistry()
	reg.ObserveHTTPRequest("health", "GET", 200, 12*time.Millisecond)
	reg.ObserveHTTPRequest("health", "GET", 200, 30*time.Millisecond)
	reg.ObserveHTTPRequest("match", "POST", 500, 2*time.Second)
	reg.SetActiveMatches(3)
	reg.IncWebSocketClients()

	var buf bytes.Buffer
	if err := reg.WritePrometheus(&buf); err != nil {
		t.Fatalf("WritePrometheus: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"memes_http_requests_total{route=\"health\",method=\"GET\",status=\"200\"} 2",
		"memes_http_requests_total{route=\"match\",method=\"POST\",status=\"500\"} 1",
		"memes_http_request_duration_seconds_bucket{route=\"health\",method=\"GET\",status=\"200\",le=\"0.025\"} 1",
		"memes_http_request_duration_seconds_bucket{route=\"health\",method=\"GET\",status=\"200\",le=\"0.05\"} 2",
		"memes_http_request_duration_seconds_bucket{route=\"health\",method=\"GET\",status=\"200\",le=\"+Inf\"} 2",
		"memes_http_request_duration_seconds_sum{route=\"match\",method=\"POST\",status=\"500\"} 2.000000000",
		"memes_websocket_clients 1",
		"memes_active_matches 3",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected output to contain %q\n%s", want, out)
		}
	}
}
