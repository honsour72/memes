package httpapi

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

type OriginPolicy struct {
	allowed map[string]struct{}
}

func NewOriginPolicy(allowedOriginsCSV string) OriginPolicy {
	policy := OriginPolicy{allowed: make(map[string]struct{})}
	for _, raw := range strings.Split(allowedOriginsCSV, ",") {
		if normalized, ok := normalizeOrigin(raw); ok {
			policy.allowed[normalized] = struct{}{}
		}
	}
	return policy
}

func (p OriginPolicy) Allows(r *http.Request, trustProxyHeaders bool) bool {
	rawOrigin := strings.TrimSpace(r.Header.Get("Origin"))
	if rawOrigin == "" {
		return true
	}
	origin, ok := normalizeOrigin(rawOrigin)
	if !ok {
		return false
	}
	if origin == effectiveRequestOrigin(r, trustProxyHeaders) {
		return true
	}
	_, ok = p.allowed[origin]
	return ok
}

func normalizeOrigin(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.Host == "" || parsed.Hostname() == "" {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if parsed.Path != "" || parsed.RawPath != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	hostname := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	host := hostname
	if strings.Contains(hostname, ":") {
		host = "[" + hostname + "]"
	}
	if port != "" {
		host = net.JoinHostPort(hostname, port)
	}
	return scheme + "://" + host, true
}

func effectiveRequestOrigin(r *http.Request, trustProxyHeaders bool) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if trustProxyHeaders {
		forwarded := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")))
		if forwarded == "http" || forwarded == "https" {
			scheme = forwarded
		}
	}
	origin, ok := normalizeOrigin(scheme + "://" + r.Host)
	if !ok {
		return ""
	}
	return origin
}
