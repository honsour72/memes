package httpapi

import (
	"bufio"
	"errors"
	"net"
	"net/http"
)

// metricsRecorder captures the status code for the top-level metrics wrapper
// while still supporting websocket upgrades via Hijacker passthrough.
type metricsRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (m *metricsRecorder) WriteHeader(code int) {
	if !m.wroteHeader {
		m.status = code
		m.wroteHeader = true
	}
	m.ResponseWriter.WriteHeader(code)
}

func (m *metricsRecorder) Write(p []byte) (int, error) {
	if !m.wroteHeader {
		m.wroteHeader = true
	}
	return m.ResponseWriter.Write(p)
}

func (m *metricsRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := m.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("httpapi: underlying ResponseWriter does not support Hijacker")
	}
	m.wroteHeader = true
	return hj.Hijack()
}
