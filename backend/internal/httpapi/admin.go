package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"memes-backend/internal/storage"
	"memes-backend/internal/store"
)

// Admin is the admin-side slice of the backend. It gates on a static bearer
// token from env (ADMIN_TOKEN). If the token is empty, every admin route
// returns 404 — a safe default so deployments without explicit admin setup
// don't accidentally expose upload endpoints.
type Admin struct {
	Store         *store.Store
	Storage       storage.Storage
	Token         string
	Username      string
	Password      string
	SessionSecret string
}

// Constraints for uploads. Anything larger or smaller is rejected so we don't
// burn disk or end up with unreadable thumbnails on the table view.
const (
	maxUploadBytes = 5 * 1024 * 1024 // 5 MB
	minImageSide   = 100

	adminCookieName = "meme_admin_session"
	adminSessionTTL = 24 * time.Hour
)

var allowedMimes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// enabled reports whether admin features are configured.
func (a *Admin) enabled() bool {
	return a.Token != "" || a.passwordLoginEnabled()
}

func (a *Admin) passwordLoginEnabled() bool {
	return a.Username != "" && a.Password != "" && a.SessionSecret != ""
}

// requireAdmin accepts either a bearer token (for bots/scripts) or a signed
// HttpOnly session cookie (for the browser admin UI).
func (a *Admin) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.enabled() {
			http.NotFound(w, r)
			return
		}
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			if a.validSession(r) {
				next(w, r)
				return
			}
			writeError(w, http.StatusUnauthorized, "admin auth required")
			return
		}
		token := strings.TrimPrefix(auth, "Bearer ")
		if a.Token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(a.Token)) != 1 {
			writeError(w, http.StatusForbidden, "invalid admin token")
			return
		}
		next(w, r)
	}
}

// handleAdmin is the central dispatcher for /api/v1/admin/... routes.
// Uses path prefix matching (same style as handleMatchByCodeWithGame) so we
// don't pull in a router dependency.
func (a *Admin) handleAdmin(w http.ResponseWriter, r *http.Request) {
	if !a.enabled() {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, apiV1Prefix+"/admin/")
	parts := strings.Split(rest, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	switch parts[0] {
	case "login":
		a.handleLogin(w, r)
	case "logout":
		a.handleLogout(w, r)
	case "session":
		a.requireAdmin(a.handleSession)(w, r)
	case "games":
		if len(parts) != 1 {
			http.NotFound(w, r)
			return
		}
		a.requireAdmin(a.handleGames)(w, r)
	case "summary":
		a.requireAdmin(a.handleSummary)(w, r)
	case "memes":
		a.handleMemes(w, r, parts[1:])
	case "situations":
		a.handleSituations(w, r, parts[1:])
	case "tags":
		a.handleTags(w, r, parts[1:])
	case "suggestions":
		a.handleSuggestions(w, r, parts[1:])
	default:
		http.NotFound(w, r)
	}
}

type adminLoginJSON struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *Admin) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !a.passwordLoginEnabled() {
		writeError(w, http.StatusServiceUnavailable, "admin password login is not configured")
		return
	}
	var body adminLoginJSON
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if subtle.ConstantTimeCompare([]byte(body.Username), []byte(a.Username)) != 1 ||
		subtle.ConstantTimeCompare([]byte(body.Password), []byte(a.Password)) != 1 {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	expires := time.Now().Add(adminSessionTTL)
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookieName,
		Value:    a.signSession(body.Username, expires),
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(adminSessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   adminCookieSecure(r),
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *Admin) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   adminCookieSecure(r),
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func adminCookieSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func (a *Admin) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *Admin) signSession(username string, expires time.Time) string {
	payload := fmt.Sprintf("%s|%d", username, expires.Unix())
	mac := hmac.New(sha256.New, []byte(a.SessionSecret))
	_, _ = mac.Write([]byte(payload))
	sig := mac.Sum(nil)
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func (a *Admin) validSession(r *http.Request) bool {
	cookie, err := r.Cookie(adminCookieName)
	if err != nil || cookie.Value == "" || !a.passwordLoginEnabled() {
		return false
	}
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 2 {
		return false
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(a.SessionSecret))
	_, _ = mac.Write(payloadBytes)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return false
	}
	payload := string(payloadBytes)
	payloadParts := strings.Split(payload, "|")
	if len(payloadParts) != 2 || payloadParts[0] != a.Username {
		return false
	}
	expiresUnix, err := strconv.ParseInt(payloadParts[1], 10, 64)
	if err != nil {
		return false
	}
	return time.Now().Before(time.Unix(expiresUnix, 0))
}

// adminMemeDTO mirrors store.MemeListItem with serialization-friendly nullable handling.
type adminMemeDTO struct {
	ID       string   `json:"id"`
	Title    *string  `json:"title"`
	ImageURL string   `json:"imageUrl"`
	Language *string  `json:"language"`
	TagIDs   []string `json:"tagIds"`
	TagSlugs []string `json:"tagSlugs"`
	IsActive bool     `json:"isActive"`
}

func memeToDTO(m *store.MemeListItem) adminMemeDTO {
	dto := adminMemeDTO{
		ID:       m.ID,
		ImageURL: m.ImageURL,
		TagIDs:   m.TagIDs,
		TagSlugs: m.TagSlugs,
		IsActive: m.IsActive,
	}
	if dto.TagIDs == nil {
		dto.TagIDs = []string{}
	}
	if dto.TagSlugs == nil {
		dto.TagSlugs = []string{}
	}
	if m.Title.Valid {
		v := m.Title.String
		dto.Title = &v
	}
	if m.Language.Valid {
		v := m.Language.String
		dto.Language = &v
	}
	return dto
}

type adminSituationDTO struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	Language *string  `json:"language"`
	TagIDs   []string `json:"tagIds"`
	TagSlugs []string `json:"tagSlugs"`
	IsActive bool     `json:"isActive"`
}

func situationToDTO(s *store.SituationListItem) adminSituationDTO {
	dto := adminSituationDTO{
		ID:       s.ID,
		Text:     s.Text,
		TagIDs:   s.TagIDs,
		TagSlugs: s.TagSlugs,
		IsActive: s.IsActive,
	}
	if dto.TagIDs == nil {
		dto.TagIDs = []string{}
	}
	if dto.TagSlugs == nil {
		dto.TagSlugs = []string{}
	}
	if s.Language.Valid {
		v := s.Language.String
		dto.Language = &v
	}
	return dto
}

type tagDTO struct {
	ID                        string `json:"id"`
	Slug                      string `json:"slug"`
	Label                     string `json:"label"`
	AppliesTo                 string `json:"appliesTo"`
	IsFilterable              bool   `json:"isFilterable"`
	IsSafeDefault             bool   `json:"isSafeDefault"`
	RequiresExplicitSelection bool   `json:"requiresExplicitSelection"`
	IsActive                  bool   `json:"isActive"`
}

func tagToDTO(t store.Tag) tagDTO {
	return tagDTO{
		ID: t.ID, Slug: t.Slug, Label: t.Label,
		AppliesTo: t.AppliesTo, IsFilterable: t.IsFilterable, IsSafeDefault: t.IsSafeDefault,
		RequiresExplicitSelection: t.RequiresExplicitSelection, IsActive: t.IsActive,
	}
}

type adminSummaryDTO struct {
	MemesTotal         int64 `json:"memesTotal"`
	MemesActive        int64 `json:"memesActive"`
	MemesHidden        int64 `json:"memesHidden"`
	SituationsTotal    int64 `json:"situationsTotal"`
	SituationsActive   int64 `json:"situationsActive"`
	SituationsHidden   int64 `json:"situationsHidden"`
	TagsTotal          int64 `json:"tagsTotal"`
	SuggestionsTotal   int64 `json:"suggestionsTotal"`
	SuggestionsPending int64 `json:"suggestionsPending"`
	MatchesTotal       int64 `json:"matchesTotal"`
	MatchesActive      int64 `json:"matchesActive"`
}

func summaryToDTO(s *store.AdminSummary) adminSummaryDTO {
	return adminSummaryDTO{
		MemesTotal:         s.MemesTotal,
		MemesActive:        s.MemesActive,
		MemesHidden:        s.MemesHidden,
		SituationsTotal:    s.SituationsTotal,
		SituationsActive:   s.SituationsActive,
		SituationsHidden:   s.SituationsHidden,
		TagsTotal:          s.TagsTotal,
		SuggestionsTotal:   s.SuggestionsTotal,
		SuggestionsPending: s.SuggestionsPending,
		MatchesTotal:       s.MatchesTotal,
		MatchesActive:      s.MatchesActive,
	}
}

func (a *Admin) handleSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	summary, err := a.Store.AdminSummary(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "admin summary", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load summary")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"summary": summaryToDTO(summary)})
}

// ─── Memes ─────────────────────────────────────────────────────────────────

func (a *Admin) handleMemes(w http.ResponseWriter, r *http.Request, rest []string) {
	if len(rest) == 0 || rest[0] == "" {
		switch r.Method {
		case http.MethodGet:
			a.requireAdmin(a.listMemes)(w, r)
		case http.MethodPost:
			a.requireAdmin(a.createMeme)(w, r)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if rest[0] == "bulk-tags" && r.Method == http.MethodPatch {
		a.requireAdmin(a.bulkUpdateMemeTags)(w, r)
		return
	}
	if len(rest) >= 2 && rest[1] == "image" && r.Method == http.MethodPatch {
		a.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
			a.replaceMemeImage(w, r, rest[0])
		})(w, r)
		return
	}
	switch r.Method {
	case http.MethodPatch:
		a.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
			a.updateMeme(w, r, rest[0])
		})(w, r)
	case http.MethodDelete:
		a.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
			a.deleteMeme(w, r, rest[0])
		})(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (a *Admin) listMemes(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	q := r.URL.Query()
	limit, offset, ok := adminPage(w, r, 100, 500)
	if !ok {
		return
	}
	active, ok := catalogStatus(w, r)
	if !ok {
		return
	}
	memes, total, err := a.Store.ListMemes(ctx, store.ListMemesOpts{
		Active: active,
		TagID:  q.Get("tagId"), Query: q.Get("q"), Limit: limit, Offset: offset,
	})
	if err != nil {
		slog.ErrorContext(ctx, "admin list memes", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list")
		return
	}
	out := make([]adminMemeDTO, len(memes))
	for i := range memes {
		out[i] = memeToDTO(&memes[i])
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"memes": out, "total": total})
}

type createMemeJSON struct {
	IsActive bool     `json:"isActive"`
	Title    string   `json:"title"`
	ImageURL string   `json:"imageUrl"`
	Language string   `json:"language"`
	TagIDs   []string `json:"tagIds"`
}

type ingestedImage struct {
	URL    string
	SHA256 string
}

var errDuplicateImage = errors.New("duplicate image")

type updateMemeJSON struct {
	Title    *string  `json:"title,omitempty"`
	Language *string  `json:"language,omitempty"`
	TagIDs   []string `json:"tagIds,omitempty"`
	IsActive *bool    `json:"isActive,omitempty"`
}

type bulkMemeTagsJSON struct {
	IDs          []string `json:"ids"`
	AddTagIDs    []string `json:"addTagIds"`
	RemoveTagIDs []string `json:"removeTagIds"`
}

func (a *Admin) createMeme(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	ct := r.Header.Get("Content-Type")
	var params store.CreateMemeParams

	switch {
	case strings.HasPrefix(ct, "multipart/form-data"):
		img, err := a.imageFromRequest(ctx, r, "")
		if err != nil {
			if isDuplicateImageError(err) {
				writeError(w, http.StatusConflict, "Такой файл уже загружен")
				return
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		params = store.CreateMemeParams{
			IsActive:    r.FormValue("isActive") == "true",
			Title:       r.FormValue("title"),
			ImageURL:    img.URL,
			ImageSHA256: img.SHA256,
			Language:    r.FormValue("language"),
			TagIDs:      parseTagIDs(r.Form["tagIds"]),
		}

	case strings.HasPrefix(ct, "application/json"):
		var body createMemeJSON
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		img, err := a.imageFromJSON(ctx, body.ImageURL, "")
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		params = store.CreateMemeParams{
			IsActive:    body.IsActive,
			Title:       body.Title,
			ImageURL:    img.URL,
			ImageSHA256: img.SHA256,
			Language:    body.Language,
			TagIDs:      body.TagIDs,
		}

	default:
		writeError(w, http.StatusUnsupportedMediaType, "use multipart/form-data or application/json")
		return
	}

	m, err := a.Store.CreateMeme(ctx, params)
	if err != nil {
		if params.ImageURL != "" && params.ImageSHA256 != "" {
			_ = a.Storage.Delete(ctx, params.ImageURL)
		}
		slog.ErrorContext(ctx, "admin create meme", "err", err)
		if writeInvalidTagAssignment(w, err) {
			return
		}
		if isDuplicateImageError(err) {
			writeError(w, http.StatusConflict, "Такой файл уже загружен")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"meme": memeToDTO(m)})
}

func (a *Admin) imageFromRequest(ctx context.Context, r *http.Request, excludeMemeID string) (ingestedImage, error) {
	ct := r.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "multipart/form-data"):
		if err := r.ParseMultipartForm(maxUploadBytes + 1024); err != nil {
			return ingestedImage{}, fmt.Errorf("invalid multipart form: %w", err)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			return ingestedImage{}, errors.New("file field required")
		}
		defer file.Close()
		if header.Size > maxUploadBytes {
			return ingestedImage{}, errors.New("file exceeds 5MB limit")
		}
		return a.ingestImage(ctx, file, header.Size, excludeMemeID)
	case strings.HasPrefix(ct, "application/json"):
		var body createMemeJSON
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return ingestedImage{}, errors.New("invalid JSON")
		}
		return a.imageFromJSON(ctx, body.ImageURL, excludeMemeID)
	default:
		return ingestedImage{}, errors.New("use multipart/form-data or application/json")
	}
}

func (a *Admin) imageFromJSON(ctx context.Context, imageURL, excludeMemeID string) (ingestedImage, error) {
	if imageURL == "" {
		return ingestedImage{}, errors.New("imageUrl required")
	}
	reader, size, err := fetchURL(ctx, imageURL)
	if err != nil {
		return ingestedImage{}, fmt.Errorf("download failed: %w", err)
	}
	defer reader.Close()
	return a.ingestImage(ctx, reader, size, excludeMemeID)
}

func (a *Admin) updateMeme(w http.ResponseWriter, r *http.Request, id string) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var body updateMemeJSON
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	m, err := a.Store.UpdateMeme(ctx, id, store.UpdateMemeParams{
		Title: body.Title, Language: body.Language, TagIDs: body.TagIDs, IsActive: body.IsActive,
	})
	if err != nil {
		slog.ErrorContext(ctx, "admin update meme", "err", err)
		if writeInvalidTagAssignment(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"meme": memeToDTO(m)})
}

func (a *Admin) replaceMemeImage(w http.ResponseWriter, r *http.Request, id string) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	current, err := a.Store.GetMemeRaw(ctx, id)
	if err != nil {
		slog.ErrorContext(ctx, "admin replace meme image: get current", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load meme")
		return
	}
	if current == nil {
		writeError(w, http.StatusNotFound, "meme not found")
		return
	}

	img, err := a.imageFromRequest(ctx, r, id)
	if err != nil {
		if isDuplicateImageError(err) {
			writeError(w, http.StatusConflict, "Такой файл уже загружен")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := a.Store.UpdateMemeImageWithHash(ctx, id, img.URL, img.SHA256)
	if err != nil {
		_ = a.Storage.Delete(ctx, img.URL)
		slog.ErrorContext(ctx, "admin replace meme image", "err", err)
		if isDuplicateImageError(err) {
			writeError(w, http.StatusConflict, "Такой файл уже загружен")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to replace image")
		return
	}
	if current.ImageURL != img.URL {
		if err := a.Storage.Delete(ctx, current.ImageURL); err != nil {
			slog.WarnContext(ctx, "admin replace meme image: old storage cleanup", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"meme": memeToDTO(updated)})
}

func (a *Admin) bulkUpdateMemeTags(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var body bulkMemeTagsJSON
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids required")
		return
	}
	if err := a.Store.BulkUpdateMemeTags(ctx, body.IDs, body.AddTagIDs, body.RemoveTagIDs); err != nil {
		slog.ErrorContext(ctx, "admin bulk meme tags", "err", err)
		if writeInvalidTagAssignment(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update tags")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": "updated"})
}

// parseTagIDs accepts either a single repeated form field or a single
// comma-separated value, since multipart clients vary in how they express
// arrays.
func parseTagIDs(values []string) []string {
	out := []string{}
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

// ingestImage validates the bytes as a supported image and writes them via
// Storage, returning the public URL.
func (a *Admin) ingestImage(ctx context.Context, src io.Reader, hintSize int64, excludeMemeID string) (ingestedImage, error) {
	if hintSize > maxUploadBytes {
		return ingestedImage{}, fmt.Errorf("file exceeds %d bytes", maxUploadBytes)
	}
	buf, err := io.ReadAll(io.LimitReader(src, maxUploadBytes+1))
	if err != nil {
		return ingestedImage{}, fmt.Errorf("read: %w", err)
	}
	if int64(len(buf)) > maxUploadBytes {
		return ingestedImage{}, fmt.Errorf("file exceeds %d bytes", maxUploadBytes)
	}

	ct := http.DetectContentType(buf)
	ext, ok := allowedMimes[ct]
	if !ok {
		return ingestedImage{}, fmt.Errorf("unsupported content type %q (allowed: jpeg, png, gif, webp)", ct)
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(buf))
	if err != nil {
		return ingestedImage{}, fmt.Errorf("image decode: %w", err)
	}
	if cfg.Width < minImageSide || cfg.Height < minImageSide {
		return ingestedImage{}, fmt.Errorf("image too small (%dx%d), minimum %dx%d", cfg.Width, cfg.Height, minImageSide, minImageSide)
	}

	sum := sha256.Sum256(buf)
	hash := hex.EncodeToString(sum[:])
	exists, err := a.Store.MemeImageHashExists(ctx, hash, excludeMemeID)
	if err != nil {
		return ingestedImage{}, fmt.Errorf("duplicate check: %w", err)
	}
	if exists {
		return ingestedImage{}, errDuplicateImage
	}
	url, err := a.Storage.Save(ctx, bytes.NewReader(buf), ext)
	if err != nil {
		return ingestedImage{}, err
	}
	return ingestedImage{URL: url, SHA256: hash}, nil
}

func isDuplicateImageError(err error) bool {
	return err != nil && (errors.Is(err, errDuplicateImage) || strings.Contains(err.Error(), "memes_image_sha256_key") || strings.Contains(err.Error(), "duplicate key"))
}

func writeInvalidTagAssignment(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, store.ErrInvalidTagAssignment) {
		return false
	}
	writeError(w, http.StatusBadRequest, "Выбран несуществующий, архивный или неподходящий тег")
	return true
}

func (a *Admin) deleteMeme(w http.ResponseWriter, r *http.Request, id string) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := a.Store.DeleteMeme(ctx, id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to archive")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "archived"})
}

// ─── Situations ────────────────────────────────────────────────────────────

type createSituationJSON struct {
	Text     string   `json:"text"`
	Language string   `json:"language"`
	TagIDs   []string `json:"tagIds"`
	IsActive bool     `json:"isActive"`
}

type updateSituationJSON struct {
	Text     *string  `json:"text,omitempty"`
	Language *string  `json:"language,omitempty"`
	TagIDs   []string `json:"tagIds,omitempty"`
	IsActive *bool    `json:"isActive,omitempty"`
}

func (a *Admin) handleSituations(w http.ResponseWriter, r *http.Request, rest []string) {
	if len(rest) == 0 || rest[0] == "" {
		switch r.Method {
		case http.MethodGet:
			a.requireAdmin(a.listSituations)(w, r)
		case http.MethodPost:
			a.requireAdmin(a.createSituation)(w, r)
		default:
			http.NotFound(w, r)
		}
		return
	}
	switch r.Method {
	case http.MethodPatch:
		a.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
			a.updateSituation(w, r, rest[0])
		})(w, r)
	case http.MethodDelete:
		a.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
			a.deleteSituation(w, r, rest[0])
		})(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (a *Admin) listSituations(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	q := r.URL.Query()
	limit, offset, ok := adminPage(w, r, 100, 500)
	if !ok {
		return
	}
	active, ok := catalogStatus(w, r)
	if !ok {
		return
	}
	items, total, err := a.Store.ListSituations(ctx, store.ListSituationsOpts{
		Active: active,
		TagID:  q.Get("tagId"), Query: q.Get("q"), Limit: limit, Offset: offset,
	})
	if err != nil {
		slog.ErrorContext(ctx, "admin list situations", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list")
		return
	}
	out := make([]adminSituationDTO, len(items))
	for i := range items {
		out[i] = situationToDTO(&items[i])
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"situations": out, "total": total})
}

func (a *Admin) createSituation(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var body createSituationJSON
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	body.Text = strings.TrimSpace(body.Text)
	if body.Text == "" {
		writeError(w, http.StatusBadRequest, "text required")
		return
	}
	item, err := a.Store.CreateSituation(ctx, store.CreateSituationParams{
		Text: body.Text, Language: body.Language, TagIDs: body.TagIDs, IsActive: body.IsActive,
	})
	if err != nil {
		slog.ErrorContext(ctx, "admin create situation", "err", err)
		if writeInvalidTagAssignment(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"situation": situationToDTO(item)})
}

func (a *Admin) updateSituation(w http.ResponseWriter, r *http.Request, id string) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var body updateSituationJSON
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if body.Text != nil {
		v := strings.TrimSpace(*body.Text)
		if v == "" {
			writeError(w, http.StatusBadRequest, "text required")
			return
		}
		body.Text = &v
	}
	item, err := a.Store.UpdateSituation(ctx, id, store.UpdateSituationParams{
		Text: body.Text, Language: body.Language, TagIDs: body.TagIDs, IsActive: body.IsActive,
	})
	if err != nil {
		slog.ErrorContext(ctx, "admin update situation", "err", err)
		if writeInvalidTagAssignment(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"situation": situationToDTO(item)})
}

func (a *Admin) deleteSituation(w http.ResponseWriter, r *http.Request, id string) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := a.Store.DeleteSituation(ctx, id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to archive")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "archived"})
}

// ─── Tags (admin) ──────────────────────────────────────────────────────────

type createTagJSON struct {
	Slug                      string `json:"slug"`
	Label                     string `json:"label"`
	AppliesTo                 string `json:"appliesTo"`
	IsFilterable              bool   `json:"isFilterable"`
	IsSafeDefault             bool   `json:"isSafeDefault"`
	RequiresExplicitSelection bool   `json:"requiresExplicitSelection"`
}

type updateTagJSON struct {
	Label                     *string `json:"label,omitempty"`
	AppliesTo                 *string `json:"appliesTo,omitempty"`
	IsFilterable              *bool   `json:"isFilterable,omitempty"`
	IsSafeDefault             *bool   `json:"isSafeDefault,omitempty"`
	RequiresExplicitSelection *bool   `json:"requiresExplicitSelection,omitempty"`
	IsActive                  *bool   `json:"isActive,omitempty"`
}

func (a *Admin) handleTags(w http.ResponseWriter, r *http.Request, rest []string) {
	if len(rest) == 0 || rest[0] == "" {
		switch r.Method {
		case http.MethodGet:
			a.requireAdmin(a.listTags)(w, r)
		case http.MethodPost:
			a.requireAdmin(a.createTag)(w, r)
		default:
			http.NotFound(w, r)
		}
		return
	}
	id := rest[0]
	switch r.Method {
	case http.MethodPatch:
		a.requireAdmin(func(w http.ResponseWriter, r *http.Request) { a.updateTag(w, r, id) })(w, r)
	case http.MethodDelete:
		a.requireAdmin(func(w http.ResponseWriter, r *http.Request) { a.deleteTag(w, r, id) })(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (a *Admin) listTags(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	q := r.URL.Query()
	items, err := a.Store.ListTags(ctx, store.ListTagsOpts{
		AppliesTo:       q.Get("appliesTo"),
		FilterableOnly:  q.Get("filterable") == "true",
		IncludeArchived: true,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list")
		return
	}
	out := make([]tagDTO, len(items))
	for i, t := range items {
		out[i] = tagToDTO(t)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"tags": out})
}

func (a *Admin) createTag(w http.ResponseWriter, r *http.Request) {
	var body createTagJSON
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	body.Slug = strings.ToLower(strings.TrimSpace(body.Slug))
	body.Label = strings.TrimSpace(body.Label)
	if body.Slug == "" || body.Label == "" {
		writeError(w, http.StatusBadRequest, "slug and label required")
		return
	}
	if body.AppliesTo == "" {
		body.AppliesTo = "both"
	}
	if body.AppliesTo != "meme" && body.AppliesTo != "situation" && body.AppliesTo != "both" {
		writeError(w, http.StatusBadRequest, "appliesTo must be 'meme', 'situation', or 'both'")
		return
	}
	if body.IsSafeDefault && body.RequiresExplicitSelection {
		writeError(w, http.StatusBadRequest, "tag cannot be default and explicit-only at the same time")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	t, err := a.Store.CreateTag(ctx, store.CreateTagParams{
		Slug: body.Slug, Label: body.Label, AppliesTo: body.AppliesTo,
		IsFilterable: body.IsFilterable, IsSafeDefault: body.IsSafeDefault,
		RequiresExplicitSelection: body.RequiresExplicitSelection,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to create: "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"tag": tagToDTO(*t)})
}

func (a *Admin) updateTag(w http.ResponseWriter, r *http.Request, id string) {
	var body updateTagJSON
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if body.AppliesTo != nil {
		v := *body.AppliesTo
		if v != "meme" && v != "situation" && v != "both" {
			writeError(w, http.StatusBadRequest, "appliesTo must be 'meme', 'situation', or 'both'")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	t, err := a.Store.UpdateTag(ctx, id, store.UpdateTagParams{
		Label: body.Label, AppliesTo: body.AppliesTo,
		IsFilterable: body.IsFilterable, IsSafeDefault: body.IsSafeDefault,
		RequiresExplicitSelection: body.RequiresExplicitSelection,
		IsActive:                  body.IsActive,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to update: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"tag": tagToDTO(*t)})
}

func (a *Admin) deleteTag(w http.ResponseWriter, r *http.Request, id string) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := a.Store.DeleteTag(ctx, id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to archive")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "archived"})
}

// ─── Public tags (unauthenticated, used by CreateMatch page) ──────────────

func (a *AppWithGame) handlePublicTags(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	q := r.URL.Query()
	// Default the public endpoint to filterable=true so internal organisation
	// tags don't leak into the lobby UI. Callers can opt out with ?filterable=all.
	filterable := q.Get("filterable") != "all"
	items, err := a.Store.ListTags(ctx, store.ListTagsOpts{
		AppliesTo:      q.Get("appliesTo"),
		FilterableOnly: filterable,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list")
		return
	}
	out := make([]tagDTO, len(items))
	for i, t := range items {
		out[i] = tagToDTO(t)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"tags": out})
}
