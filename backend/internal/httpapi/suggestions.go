package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"memes-backend/internal/store"
)

type suggestionNotifier interface {
	NotifySuggestion(ctx context.Context, sug *store.Suggestion) error
}

type suggestionLimiter struct {
	mu      sync.Mutex
	window  time.Duration
	limit   int
	buckets map[string]*suggestionBucket
}

type suggestionBucket struct {
	count   int
	resetAt time.Time
}

func newSuggestionLimiter(limit int, window time.Duration) *suggestionLimiter {
	return &suggestionLimiter{
		window:  window,
		limit:   limit,
		buckets: make(map[string]*suggestionBucket),
	}
}

func (l *suggestionLimiter) allow(key string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[key]
	if b == nil || now.After(b.resetAt) {
		b = &suggestionBucket{count: 0, resetAt: now.Add(l.window)}
		l.buckets[key] = b
	}
	if b.count >= l.limit {
		return false, time.Until(b.resetAt)
	}
	b.count++
	return true, 0
}

func (a *AppWithGame) SetSuggestionNotifier(n suggestionNotifier) {
	a.SuggestionNotifier = n
}

func (a *AppWithGame) handleSuggestMeme(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if a == nil || a.Store == nil {
		http.Error(w, "suggestions unavailable", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Kind     string   `json:"kind"`
		Title    string   `json:"title"`
		ImageURL string   `json:"imageUrl"`
		Text     string   `json:"text"`
		Language string   `json:"language"`
		Notes    string   `json:"notes"`
		TagIDs   []string `json:"tagIds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Kind = strings.TrimSpace(req.Kind)
	if req.Kind == "" {
		req.Kind = "meme"
	}
	req.Title = strings.TrimSpace(req.Title)
	req.ImageURL = strings.TrimSpace(req.ImageURL)
	req.Text = strings.TrimSpace(req.Text)
	req.Language = strings.TrimSpace(req.Language)
	req.Notes = strings.TrimSpace(req.Notes)
	switch req.Kind {
	case "meme":
		if req.Title == "" {
			writeError(w, http.StatusBadRequest, "title required")
			return
		}
		if req.ImageURL == "" {
			writeError(w, http.StatusBadRequest, "imageUrl required")
			return
		}
		if _, err := validateRemoteImageURL(req.ImageURL); err != nil {
			writeError(w, http.StatusBadRequest, "imageUrl must be a public HTTPS URL")
			return
		}
	case "situation":
		if req.Text == "" {
			writeError(w, http.StatusBadRequest, "text required")
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "kind must be 'meme' or 'situation'")
		return
	}

	ipHash := hashSuggestionIP(requestClientIP(r))
	if a.SuggestionLimiter != nil {
		allowed, retryAfter := a.SuggestionLimiter.allow(ipHash)
		if !allowed {
			w.Header().Set("Retry-After", fmt.Sprintf("%.0f", retryAfter.Seconds()))
			writeError(w, http.StatusTooManyRequests, "too many suggestions from this IP")
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	sug, err := a.Store.CreateSuggestion(ctx, store.CreateSuggestionParams{
		Kind:            req.Kind,
		Title:           req.Title,
		ImageURL:        req.ImageURL,
		Text:            req.Text,
		Language:        req.Language,
		Notes:           req.Notes,
		TagIDs:          req.TagIDs,
		SubmitterIPHash: ipHash,
	})
	if err != nil {
		slog.ErrorContext(ctx, "create suggestion", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to submit suggestion")
		return
	}
	if a.SuggestionNotifier != nil {
		if err := a.SuggestionNotifier.NotifySuggestion(ctx, sug); err != nil {
			slog.WarnContext(ctx, "telegram suggestion notification failed", "err", err)
		}
	}

	writeJSON(w, http.StatusCreated, map[string]any{"suggestion": suggestionToDTO(*sug)})
}

func requestClientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		if i := strings.IndexByte(fwd, ','); i >= 0 {
			return strings.TrimSpace(fwd[:i])
		}
		return strings.TrimSpace(fwd)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func hashSuggestionIP(ip string) string {
	sum := sha256.Sum256([]byte(ip))
	return hex.EncodeToString(sum[:])
}

type suggestionDTO struct {
	ID             string     `json:"id"`
	Kind           string     `json:"kind"`
	Title          *string    `json:"title"`
	ImageURL       *string    `json:"imageUrl"`
	Text           *string    `json:"text"`
	Language       *string    `json:"language"`
	Notes          *string    `json:"notes"`
	TagIDs         []string   `json:"tagIds"`
	Status         string     `json:"status"`
	ModerationNote *string    `json:"moderationNote"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	ReviewedAt     *time.Time `json:"reviewedAt,omitempty"`
	MemeID         *string    `json:"memeId,omitempty"`
	SituationID    *string    `json:"situationId,omitempty"`
}

func suggestionToDTO(s store.Suggestion) suggestionDTO {
	dto := suggestionDTO{
		ID:        s.ID,
		Kind:      s.Kind,
		TagIDs:    s.TagIDs,
		Status:    s.Status,
		CreatedAt: s.CreatedAt,
		UpdatedAt: s.UpdatedAt,
	}
	if s.Title.Valid {
		v := s.Title.String
		dto.Title = &v
	}
	if s.ImageURL.Valid {
		v := s.ImageURL.String
		dto.ImageURL = &v
	}
	if s.Text.Valid {
		v := s.Text.String
		dto.Text = &v
	}
	if s.Language.Valid {
		v := s.Language.String
		dto.Language = &v
	}
	if s.Notes.Valid {
		v := s.Notes.String
		dto.Notes = &v
	}
	if s.ModerationNote.Valid {
		v := s.ModerationNote.String
		dto.ModerationNote = &v
	}
	if s.ReviewedAt.Valid {
		v := s.ReviewedAt.Time
		dto.ReviewedAt = &v
	}
	if s.MemeID.Valid {
		v := s.MemeID.String
		dto.MemeID = &v
	}
	if s.SituationID.Valid {
		v := s.SituationID.String
		dto.SituationID = &v
	}
	return dto
}

func (a *Admin) handleSuggestions(w http.ResponseWriter, r *http.Request, rest []string) {
	if len(rest) == 0 || rest[0] == "" {
		switch r.Method {
		case http.MethodGet:
			a.requireAdmin(a.listSuggestions)(w, r)
		default:
			http.NotFound(w, r)
		}
		return
	}
	id := rest[0]
	if len(rest) == 2 && r.Method == http.MethodPost {
		action := rest[1]
		switch action {
		case "approve":
			a.requireAdmin(func(w http.ResponseWriter, r *http.Request) { a.approveSuggestion(w, r, id) })(w, r)
		case "reject":
			a.requireAdmin(func(w http.ResponseWriter, r *http.Request) { a.rejectSuggestion(w, r, id) })(w, r)
		default:
			http.NotFound(w, r)
		}
		return
	}
	http.NotFound(w, r)
}

func (a *Admin) listSuggestions(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	status := r.URL.Query().Get("status")
	items, err := a.Store.ListSuggestions(ctx, store.ListSuggestionsOpts{
		Status: status,
		Limit:  100,
	})
	if err != nil {
		slog.ErrorContext(ctx, "admin list suggestions", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list suggestions")
		return
	}
	out := make([]suggestionDTO, 0, len(items))
	for _, sug := range items {
		out = append(out, suggestionToDTO(sug))
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": out})
}

func (a *Admin) approveSuggestion(w http.ResponseWriter, r *http.Request, id string) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	sug, err := a.Store.GetSuggestionByID(ctx, id)
	if err != nil {
		slog.ErrorContext(ctx, "get suggestion", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load suggestion")
		return
	}
	if sug == nil {
		writeError(w, http.StatusNotFound, "suggestion not found")
		return
	}
	if sug.Status != "pending" {
		writeError(w, http.StatusBadRequest, "suggestion already reviewed")
		return
	}
	if sug.Kind == "situation" {
		item, err := a.Store.CreateSituation(ctx, store.CreateSituationParams{
			Text:     sug.Text.String,
			Language: sug.Language.String,
			TagIDs:   sug.TagIDs,
		})
		if err != nil {
			slog.ErrorContext(ctx, "approve suggestion: create situation", "err", err)
			writeError(w, http.StatusInternalServerError, "failed to create situation")
			return
		}
		if err := a.Store.UpdateSuggestionModerationWithEntity(ctx, id, "approved", "", "", item.ID); err != nil {
			slog.ErrorContext(ctx, "approve suggestion: update status", "err", err)
			writeError(w, http.StatusInternalServerError, "failed to approve suggestion")
			return
		}
		updated, _ := a.Store.GetSuggestionByID(ctx, id)
		if updated == nil {
			updated = sug
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"suggestion": suggestionToDTO(*updated),
			"situation":  situationToDTO(item),
		})
		return
	}
	img, err := a.imageFromJSON(ctx, sug.ImageURL.String, "")
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to import suggested image: "+err.Error())
		return
	}
	meme, err := a.Store.CreateMeme(ctx, store.CreateMemeParams{
		Title:       sug.Title.String,
		ImageURL:    img.URL,
		ImageSHA256: img.SHA256,
		Language:    sug.Language.String,
		TagIDs:      sug.TagIDs,
	})
	if err != nil {
		if a.Storage != nil {
			_ = a.Storage.Delete(ctx, img.URL)
		}
		slog.ErrorContext(ctx, "approve suggestion: create meme", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to create meme")
		return
	}
	if err := a.Store.UpdateSuggestionModeration(ctx, id, "approved", "", meme.ID); err != nil {
		slog.ErrorContext(ctx, "approve suggestion: update status", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to approve suggestion")
		return
	}
	updated, _ := a.Store.GetSuggestionByID(ctx, id)
	if updated == nil {
		updated = sug
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"suggestion": suggestionToDTO(*updated),
		"meme":       memeToDTO(meme),
	})
}

func (a *Admin) rejectSuggestion(w http.ResponseWriter, r *http.Request, id string) {
	var body struct {
		ModerationNote string `json:"moderationNote"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := a.Store.UpdateSuggestionModeration(ctx, id, "rejected", strings.TrimSpace(body.ModerationNote), ""); err != nil {
		slog.ErrorContext(ctx, "reject suggestion", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to reject suggestion")
		return
	}
	sug, _ := a.Store.GetSuggestionByID(ctx, id)
	if sug == nil {
		writeError(w, http.StatusNotFound, "suggestion not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestion": suggestionToDTO(*sug)})
}

type telegramNotifier struct {
	token  string
	chatID string
	client *http.Client
}

func NewTelegramSuggestionNotifier(token, chatID string) suggestionNotifier {
	if token == "" || chatID == "" {
		return nil
	}
	return &telegramNotifier{
		token:  token,
		chatID: chatID,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (n *telegramNotifier) NotifySuggestion(ctx context.Context, sug *store.Suggestion) error {
	if n == nil {
		return nil
	}
	title := sug.Title.String
	if title == "" {
		title = sug.Text.String
	}
	text := fmt.Sprintf("New %s suggestion\nTitle: %s", sug.Kind, title)
	if sug.ImageURL.Valid && sug.ImageURL.String != "" {
		text += "\nImage: " + sug.ImageURL.String
	}
	if sug.Notes.Valid && sug.Notes.String != "" {
		text += "\nNotes: " + sug.Notes.String
	}
	payload := map[string]string{
		"chat_id": n.chatID,
		"text":    text,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", n.token), strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("telegram sendMessage returned HTTP %d", resp.StatusCode)
	}
	return nil
}
