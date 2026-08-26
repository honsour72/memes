package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	remoteImageRequestTimeout = 15 * time.Second
	remoteImageDialTimeout    = 5 * time.Second
	remoteImageMaxRedirects   = 5
)

type remoteIPResolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

type remoteNetworkDialer interface {
	DialContext(context.Context, string, string) (net.Conn, error)
}

var nonPublicRemotePrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001:10::/28"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

func fetchURL(ctx context.Context, rawURL string) (io.ReadCloser, int64, error) {
	parsed, err := validateRemoteImageURL(rawURL)
	if err != nil {
		return nil, 0, err
	}

	client := newRemoteImageClient(net.DefaultResolver, &net.Dialer{
		Timeout:   remoteImageDialTimeout,
		KeepAlive: -1,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxUploadBytes {
		resp.Body.Close()
		return nil, 0, errors.New("remote file too large")
	}
	return resp.Body, resp.ContentLength, nil
}

func validateRemoteImageURL(rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid image URL: %w", err)
	}
	if parsed.Scheme != "https" {
		return nil, errors.New("image URL must use HTTPS")
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return nil, errors.New("image URL host is required")
	}
	if parsed.User != nil {
		return nil, errors.New("image URL must not contain credentials")
	}
	host := parsed.Hostname()
	if strings.Contains(host, "%") {
		return nil, errors.New("image URL IPv6 zones are not allowed")
	}
	normalizedHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if normalizedHost == "localhost" || strings.HasSuffix(normalizedHost, ".localhost") {
		return nil, errors.New("image URL resolves to a non-public address")
	}
	if ip := net.ParseIP(host); ip != nil && !isPublicRemoteIP(ip) {
		return nil, errors.New("image URL resolves to a non-public address")
	}
	return parsed, nil
}

func newRemoteImageClient(resolver remoteIPResolver, dialer remoteNetworkDialer) *http.Client {
	transport := &http.Transport{
		Proxy:                  nil,
		DialContext:            safeRemoteDialContext(resolver, dialer),
		DisableKeepAlives:      true,
		TLSHandshakeTimeout:    remoteImageDialTimeout,
		ResponseHeaderTimeout:  10 * time.Second,
		MaxResponseHeaderBytes: 1 << 20,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   remoteImageRequestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= remoteImageMaxRedirects {
				return errors.New("too many image URL redirects")
			}
			_, err := validateRemoteImageURL(req.URL.String())
			return err
		},
	}
}

func safeRemoteDialContext(resolver remoteIPResolver, dialer remoteNetworkDialer) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, fmt.Errorf("invalid remote address: %w", err)
		}
		if strings.Contains(host, "%") {
			return nil, errors.New("remote IPv6 zones are not allowed")
		}

		addresses := []net.IPAddr{}
		if ip := net.ParseIP(host); ip != nil {
			addresses = append(addresses, net.IPAddr{IP: ip})
		} else {
			addresses, err = resolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, fmt.Errorf("resolve image URL host: %w", err)
			}
		}
		if len(addresses) == 0 {
			return nil, errors.New("image URL host has no addresses")
		}
		for _, address := range addresses {
			if !isPublicRemoteIP(address.IP) {
				return nil, errors.New("image URL resolves to a non-public address")
			}
		}

		var dialErrors []error
		for _, resolved := range addresses {
			connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
			if err == nil {
				return connection, nil
			}
			dialErrors = append(dialErrors, err)
		}
		return nil, fmt.Errorf("connect to image URL: %w", errors.Join(dialErrors...))
	}
}

func isPublicRemoteIP(ip net.IP) bool {
	address, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsMulticast() || address.IsUnspecified() {
		return false
	}
	for _, prefix := range nonPublicRemotePrefixes {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}
