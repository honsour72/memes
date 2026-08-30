package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"memes-backend/internal/logging"
	"memes-backend/internal/playersession"
	"memes-backend/internal/store"
)

var errInvalidAuthorization = errors.New("invalid Authorization header")

type authError struct {
	Status  int
	Message string
	Cause   error
}

func bearerToken(r *http.Request) (string, error) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", errInvalidAuthorization
	}
	return parts[1], nil
}

func unauthorized(message string) *authError {
	return &authError{Status: http.StatusUnauthorized, Message: message}
}

func forbidden(message string) *authError {
	return &authError{Status: http.StatusForbidden, Message: message}
}

func notFoundAuthError() *authError {
	return &authError{Status: http.StatusNotFound, Message: "match not found"}
}

func internalAuthError(err error) *authError {
	return &authError{Status: http.StatusInternalServerError, Message: "authentication failed", Cause: err}
}

func (a *AppWithGame) authenticateToken(ctx context.Context, code, rawToken string, requireActive bool) (*store.Match, *store.Player, *authError) {
	m, err := a.Store.GetMatchByCode(ctx, code)
	if err != nil {
		return nil, nil, internalAuthError(err)
	}
	if m == nil {
		return nil, nil, notFoundAuthError()
	}
	player, authErr := a.authenticateTokenForMatch(ctx, m, rawToken, requireActive)
	return m, player, authErr
}

func (a *AppWithGame) authenticateTokenForMatch(ctx context.Context, m *store.Match, rawToken string, requireActive bool) (*store.Player, *authError) {
	if m == nil {
		return nil, notFoundAuthError()
	}
	tokenHash, err := playersession.Hash(rawToken)
	if err != nil {
		return nil, unauthorized("invalid player token")
	}

	p, err := a.Store.GetPlayerBySessionTokenHash(ctx, tokenHash)
	if err != nil {
		return nil, internalAuthError(err)
	}
	if p == nil {
		return nil, unauthorized("invalid player token")
	}
	if p.MatchID != m.ID {
		return nil, forbidden("player token belongs to another match")
	}
	if requireActive && !p.IsActive {
		return nil, forbidden("player is inactive")
	}
	return p, nil
}

func (a *AppWithGame) requirePlayer(w http.ResponseWriter, r *http.Request, code string) (*store.Match, *store.Player, bool) {
	rawToken, err := bearerToken(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Bearer player token required")
		return nil, nil, false
	}

	baseCtx := logging.WithMatchCode(r.Context(), code)
	queryCtx, cancel := context.WithTimeout(baseCtx, 5*time.Second)
	defer cancel()
	m, p, authErr := a.authenticateToken(queryCtx, code, rawToken, true)
	if authErr != nil {
		writeError(w, authErr.Status, authErr.Message)
		return nil, nil, false
	}

	logging.AttachContextToRequest(r, logging.WithPlayerID(baseCtx, p.ID))
	return m, p, true
}
