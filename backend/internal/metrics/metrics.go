package metrics

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Registry struct {
	mu       sync.Mutex
	requests map[requestKey]*requestStats

	websocketCount atomic.Int64
	activeMatches  atomic.Int64
}

type requestKey struct {
	route  string
	method string
	status int
}

type requestStats struct {
	count   uint64
	sum     time.Duration
	buckets []uint64
}

var requestDurationBuckets = []time.Duration{
	5 * time.Millisecond,
	10 * time.Millisecond,
	25 * time.Millisecond,
	50 * time.Millisecond,
	100 * time.Millisecond,
	250 * time.Millisecond,
	500 * time.Millisecond,
	1 * time.Second,
	2500 * time.Millisecond,
	5 * time.Second,
}

func NewRegistry() *Registry {
	return &Registry{requests: make(map[requestKey]*requestStats)}
}

func (r *Registry) ObserveHTTPRequest(route, method string, status int, duration time.Duration) {
	if r == nil {
		return
	}
	key := requestKey{route: route, method: method, status: status}
	r.mu.Lock()
	stat := r.requests[key]
	if stat == nil {
		stat = &requestStats{buckets: make([]uint64, len(requestDurationBuckets)+1)}
		r.requests[key] = stat
	}
	stat.count++
	stat.sum += duration
	for i, bucket := range requestDurationBuckets {
		if duration <= bucket {
			stat.buckets[i]++
		}
	}
	stat.buckets[len(stat.buckets)-1]++
	r.mu.Unlock()
}

func (r *Registry) IncWebSocketClients() {
	if r != nil {
		r.websocketCount.Add(1)
	}
}

func (r *Registry) DecWebSocketClients() {
	if r != nil {
		r.websocketCount.Add(-1)
	}
}

func (r *Registry) SetActiveMatches(n int64) {
	if r != nil {
		r.activeMatches.Store(n)
	}
}

func (r *Registry) IncActiveMatches() {
	if r != nil {
		r.activeMatches.Add(1)
	}
}

func (r *Registry) DecActiveMatches() {
	if r != nil {
		r.activeMatches.Add(-1)
	}
}

func (r *Registry) WebSocketClients() int64 {
	if r == nil {
		return 0
	}
	return r.websocketCount.Load()
}

func (r *Registry) ActiveMatches() int64 {
	if r == nil {
		return 0
	}
	return r.activeMatches.Load()
}

func (r *Registry) WritePrometheus(w io.Writer) error {
	if r == nil {
		return nil
	}

	if _, err := io.WriteString(w, "# HELP memes_http_requests_total Total HTTP requests observed.\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "# TYPE memes_http_requests_total counter\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "# HELP memes_http_request_duration_seconds Request duration histogram.\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "# TYPE memes_http_request_duration_seconds histogram\n"); err != nil {
		return err
	}

	r.mu.Lock()
	keys := make([]requestKey, 0, len(r.requests))
	for k := range r.requests {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].route != keys[j].route {
			return keys[i].route < keys[j].route
		}
		if keys[i].method != keys[j].method {
			return keys[i].method < keys[j].method
		}
		return keys[i].status < keys[j].status
	})
	for _, k := range keys {
		stat := r.requests[k]
		labels := fmt.Sprintf(`route="%s",method="%s",status="%d"`, escapeLabel(k.route), escapeLabel(k.method), k.status)
		if _, err := fmt.Fprintf(w, "memes_http_requests_total{%s} %d\n", labels, stat.count); err != nil {
			r.mu.Unlock()
			return err
		}
		for i, bucket := range requestDurationBuckets {
			if _, err := fmt.Fprintf(w, "memes_http_request_duration_seconds_bucket{%s,le=\"%g\"} %d\n", labels, bucket.Seconds(), stat.buckets[i]); err != nil {
				r.mu.Unlock()
				return err
			}
		}
		if _, err := fmt.Fprintf(w, "memes_http_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\n", labels, stat.buckets[len(stat.buckets)-1]); err != nil {
			r.mu.Unlock()
			return err
		}
		if _, err := fmt.Fprintf(w, "memes_http_request_duration_seconds_sum{%s} %.9f\n", labels, stat.sum.Seconds()); err != nil {
			r.mu.Unlock()
			return err
		}
		if _, err := fmt.Fprintf(w, "memes_http_request_duration_seconds_count{%s} %d\n", labels, stat.count); err != nil {
			r.mu.Unlock()
			return err
		}
	}
	r.mu.Unlock()

	if _, err := fmt.Fprintf(w, "# HELP memes_websocket_clients Current connected websocket clients.\n"); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "# TYPE memes_websocket_clients gauge\nmemes_websocket_clients %d\n", r.WebSocketClients()); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "# HELP memes_active_matches Matches currently waiting for players or in progress.\n"); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "# TYPE memes_active_matches gauge\nmemes_active_matches %d\n", r.ActiveMatches()); err != nil {
		return err
	}
	return nil
}

func escapeLabel(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}
