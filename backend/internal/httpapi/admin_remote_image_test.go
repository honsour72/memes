package httpapi

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"memes-backend/internal/store"
)

func TestFetchURLRejectsNonHTTPS(t *testing.T) {
	restoreDefaultTransport(t, staticResponseTransport{})

	body, _, err := fetchURL(context.Background(), "http://images.example/meme.jpg")
	if body != nil {
		body.Close()
	}
	if err == nil {
		t.Fatal("HTTP image URL was accepted")
	}
}

func TestFetchURLRejectsNonPublicDestinations(t *testing.T) {
	restoreDefaultTransport(t, staticResponseTransport{})

	urls := []string{
		"https://localhost/meme.jpg",
		"https://127.0.0.1/meme.jpg",
		"https://10.20.30.40/meme.jpg",
		"https://100.64.0.1/meme.jpg",
		"https://169.254.169.254/latest/meta-data",
		"https://192.168.1.1/meme.jpg",
		"https://[::1]/meme.jpg",
		"https://[fc00::1]/meme.jpg",
		"https://[fe80::1]/meme.jpg",
	}
	for _, rawURL := range urls {
		t.Run(rawURL, func(t *testing.T) {
			body, _, err := fetchURL(context.Background(), rawURL)
			if body != nil {
				body.Close()
			}
			if err == nil {
				t.Fatalf("non-public image URL was accepted: %s", rawURL)
			}
		})
	}
}

func TestCreateMemeKeepExternalCannotBypassSafeDownload(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sql mock: %v", err)
	}
	defer db.Close()

	a := &Admin{Store: store.New(db)}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/memes", strings.NewReader(`{
		"title":"private probe",
		"imageUrl":"https://127.0.0.1/internal",
		"keepExternal":true
	}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	a.createMeme(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("create external meme: got HTTP %d, want 400; body=%s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations: %v", err)
	}
}

func TestApproveMemeSuggestionRejectsPrivateImageURL(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sql mock: %v", err)
	}
	defer db.Close()

	const suggestionID = "a26d32be-6b2d-485d-b7ee-2e7ee14ab1de"
	suggestionColumns := []string{
		"id", "kind", "title", "image_url", "text", "language", "notes", "tag_ids",
		"submitter_ip_hash", "status", "meme_id", "situation_id", "moderation_note",
		"created_at", "updated_at", "reviewed_at",
	}
	now := time.Now()
	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT id, kind, title, image_url, text, language, notes, tag_ids, submitter_ip_hash, status, meme_id, situation_id, moderation_note, created_at, updated_at, reviewed_at
		FROM suggestions WHERE id = $1
	`)).WithArgs(suggestionID).WillReturnRows(sqlmock.NewRows(suggestionColumns).AddRow(
		suggestionID, "meme", "private image", "https://127.0.0.1/internal", nil, "ru", nil, "{}",
		"ip-hash", "pending", nil, nil, nil, now, now, nil,
	))

	a := &Admin{Store: store.New(db)}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/suggestions/"+suggestionID+"/approve", nil)
	w := httptest.NewRecorder()

	a.approveSuggestion(w, req, suggestionID)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("approve suggestion: got HTTP %d, want 400; body=%s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations: %v", err)
	}
}

func TestSuggestionRejectsUnsafeImageURLAtSubmission(t *testing.T) {
	urls := []string{
		"http://images.example/meme.jpg",
		"https://localhost/meme.jpg",
		"https://127.0.0.1/internal",
		"https://169.254.169.254/latest/meta-data",
	}
	for _, imageURL := range urls {
		t.Run(imageURL, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("create sql mock: %v", err)
			}
			defer db.Close()

			a := NewAppWithGame(db)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/suggestions", strings.NewReader(`{
				"kind":"meme",
				"title":"unsafe suggestion",
				"imageUrl":"`+imageURL+`"
			}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			a.handleSuggestMeme(w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("submit suggestion: got HTTP %d, want 400; body=%s", w.Code, w.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("database expectations: %v", err)
			}
		})
	}
}

func TestRemoteImageClientRejectsUnsafeRedirects(t *testing.T) {
	targets := []string{
		"http://cdn.example/meme.jpg",
		"https://127.0.0.1/internal",
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			calls := 0
			client := newRemoteImageClient(nil, nil)
			client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return redirectResponse(req, target), nil
				}
				return okResponse(req), nil
			})

			resp, err := client.Get("https://images.example/start")
			if resp != nil {
				resp.Body.Close()
			}
			if err == nil {
				t.Fatalf("unsafe redirect was followed: %s", target)
			}
		})
	}
}

func TestRemoteImageClientLimitsRedirects(t *testing.T) {
	calls := 0
	client := newRemoteImageClient(nil, nil)
	client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return redirectResponse(req, "https://images.example/next"), nil
	})

	resp, err := client.Get("https://images.example/start")
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil {
		t.Fatal("redirect loop was accepted")
	}
	if calls != 5 {
		t.Fatalf("redirect requests: got %d, want 5", calls)
	}
}

func TestSafeRemoteDialUsesValidatedIPAddress(t *testing.T) {
	resolver := staticRemoteResolver{addresses: []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}}
	dialer := &recordingRemoteDialer{}

	_, _ = safeRemoteDialContext(resolver, dialer)(context.Background(), "tcp", "images.example:443")

	if len(dialer.addresses) != 1 || dialer.addresses[0] != "93.184.216.34:443" {
		t.Fatalf("dialed addresses: got %v, want [93.184.216.34:443]", dialer.addresses)
	}
}

func TestSafeRemoteDialRejectsMixedPublicAndPrivateDNS(t *testing.T) {
	resolver := staticRemoteResolver{addresses: []net.IPAddr{
		{IP: net.ParseIP("93.184.216.34")},
		{IP: net.ParseIP("127.0.0.1")},
	}}
	dialer := &recordingRemoteDialer{}

	_, err := safeRemoteDialContext(resolver, dialer)(context.Background(), "tcp", "images.example:443")

	if err == nil {
		t.Fatal("mixed public/private DNS result was accepted")
	}
	if len(dialer.addresses) != 0 {
		t.Fatalf("dialer was called for unsafe DNS result: %v", dialer.addresses)
	}
}

type staticResponseTransport struct{}

func (staticResponseTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode:    http.StatusOK,
		Body:          io.NopCloser(strings.NewReader("fake image")),
		ContentLength: int64(len("fake image")),
		Header:        make(http.Header),
	}, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func redirectResponse(req *http.Request, location string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusFound,
		Header:     http.Header{"Location": []string{location}},
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    req,
	}
}

func okResponse(req *http.Request) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("ok")),
		Request:    req,
	}
}

type staticRemoteResolver struct {
	addresses []net.IPAddr
}

func (r staticRemoteResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return r.addresses, nil
}

type recordingRemoteDialer struct {
	addresses []string
}

func (d *recordingRemoteDialer) DialContext(_ context.Context, _, address string) (net.Conn, error) {
	d.addresses = append(d.addresses, address)
	return nil, errors.New("test dial stopped")
}

func restoreDefaultTransport(t *testing.T, replacement http.RoundTripper) {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = replacement
	t.Cleanup(func() {
		http.DefaultTransport = previous
	})
}
