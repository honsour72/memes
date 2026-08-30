package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"memes-backend/internal/logging"
)

// Timeouts for WebSocket keep-alive. Mobile carriers and Wi-Fi NAT often drop
// idle TCP connections after 60-120s without notifying either side; without
// ping/pong the server keeps zombie clients in the hub and the phone stops
// receiving state updates silently.
const (
	wsReadTimeout       = 60 * time.Second
	wsWriteTimeout      = 10 * time.Second
	wsPingInterval      = 25 * time.Second
	wsSubscribeTimeout  = 5 * time.Second
	wsSubscribeMaxBytes = 4 << 10
)

// MatchHub broadcasts match state to all subscribers of a match code.
type MatchHub struct {
	mu      sync.RWMutex
	clients map[string]map[*wsClient]struct{} // code -> set of clients
}

type wsClient struct {
	code     string
	playerID string // empty for table view
	send     chan []byte
	hub      *MatchHub
}

func NewMatchHub() *MatchHub {
	return &MatchHub{
		clients: make(map[string]map[*wsClient]struct{}),
	}
}

func (h *MatchHub) Subscribe(code, playerID string) *wsClient {
	c := &wsClient{code: code, playerID: playerID, send: make(chan []byte, 32), hub: h}
	h.mu.Lock()
	if h.clients[code] == nil {
		h.clients[code] = make(map[*wsClient]struct{})
	}
	h.clients[code][c] = struct{}{}
	h.mu.Unlock()
	return c
}

func (c *wsClient) Unsubscribe() {
	c.hub.mu.Lock()
	if set, ok := c.hub.clients[c.code]; ok {
		if _, present := set[c]; present {
			delete(set, c)
			close(c.send)
		}
		if len(set) == 0 {
			delete(c.hub.clients, c.code)
		}
	}
	c.hub.mu.Unlock()
}

func (c *wsClient) SendChan() chan []byte {
	return c.send
}

// BroadcastToMatch sends personalized state to each connected client.
// stateBuilder is called once per unique playerID (deduplicated), including
// empty string for table-view clients with no playerID.
func (h *MatchHub) BroadcastToMatch(code string, stateBuilder func(playerID string) []byte) {
	h.mu.RLock()
	// Snapshot to avoid holding the lock while building payloads (getMatchState
	// can be slow under load) and to keep iteration safe across mutations.
	clients := make([]*wsClient, 0, len(h.clients[code]))
	for c := range h.clients[code] {
		clients = append(clients, c)
	}
	h.mu.RUnlock()

	cache := make(map[string][]byte)
	for _, client := range clients {
		if _, ok := cache[client.playerID]; !ok {
			cache[client.playerID] = stateBuilder(client.playerID)
		}
		payload := cache[client.playerID]

		// Unsubscribe removes the client and closes send while holding the write
		// lock. Re-check membership and keep the read lock through this
		// non-blocking send so a stale snapshot can never race with close(send).
		h.mu.RLock()
		_, subscribed := h.clients[code][client]
		if !subscribed {
			h.mu.RUnlock()
			continue
		}
		dropped := false
		select {
		case client.send <- payload:
		default:
			dropped = true
		}
		h.mu.RUnlock()
		if dropped {
			slog.Warn("ws: dropping message to slow client",
				"match_code", code,
				"player_id", client.playerID,
			)
		}
	}
}

type wsSubscribeRequest struct {
	Type  string `json:"type"`
	Mode  string `json:"mode"`
	Token string `json:"token,omitempty"`
}

func (a *AppWithGame) resolveWSSubscription(ctx context.Context, code string, request wsSubscribeRequest) (string, *authError) {
	if request.Type != "subscribe" {
		return "", forbidden("invalid subscription")
	}
	switch request.Mode {
	case "table":
		if request.Token != "" {
			return "", forbidden("invalid subscription")
		}
		return "", nil
	case "player":
		if request.Token == "" {
			return "", unauthorized("player token required")
		}
		_, player, authErr := a.authenticateToken(ctx, code, request.Token, true)
		if authErr != nil {
			return "", authErr
		}
		return player.ID, nil
	default:
		return "", forbidden("invalid subscription")
	}
}

func closePolicyViolation(conn *websocket.Conn) {
	_ = conn.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid subscription"),
		time.Now().Add(wsWriteTimeout),
	)
}

// handleWebSocket authenticates the first subscribe frame before adding the
// connection to the hub. Player credentials never appear in the URL.
func (a *AppWithGame) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, apiV1Prefix+"/ws/match/")
	code := strings.TrimSuffix(strings.SplitN(rest, "/", 2)[0], "/")
	if code == "" {
		http.Error(w, "code required", http.StatusBadRequest)
		return
	}
	ctx := logging.WithMatchCode(r.Context(), code)
	logging.AttachContextToRequest(r, ctx)
	clientKey := a.roomRateLimitKey(r)
	if a.rejectBlockedRoomProbe(w, clientKey) {
		return
	}
	lookupCtx, lookupCancel := context.WithTimeout(ctx, 5*time.Second)
	match, err := a.Store.GetMatchByCode(lookupCtx, code)
	lookupCancel()
	if err != nil {
		slog.ErrorContext(ctx, "ws: get match", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to load match")
		return
	}
	if match == nil {
		a.recordUnknownRoom(clientKey)
		writeError(w, http.StatusNotFound, "match not found")
		return
	}

	upgrader := websocket.Upgrader{
		CheckOrigin: func(request *http.Request) bool {
			return a.OriginPolicy.Allows(request, a.TrustProxyHeaders)
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	conn.SetReadLimit(wsSubscribeMaxBytes)
	_ = conn.SetReadDeadline(time.Now().Add(wsSubscribeTimeout))
	messageType, payload, err := conn.ReadMessage()
	if err != nil || messageType != websocket.TextMessage {
		closePolicyViolation(conn)
		return
	}
	var subscription wsSubscribeRequest
	if err := json.Unmarshal(payload, &subscription); err != nil {
		closePolicyViolation(conn)
		return
	}
	playerID, authErr := a.resolveWSSubscription(ctx, code, subscription)
	if authErr != nil {
		closePolicyViolation(conn)
		return
	}

	ctx = logging.WithPlayerID(ctx, playerID)
	logging.AttachContextToRequest(r, ctx)
	_ = conn.SetReadDeadline(time.Now().Add(wsReadTimeout))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsReadTimeout))
	})

	client := a.Hub.Subscribe(code, playerID)
	defer client.Unsubscribe()
	if a != nil && a.Metrics != nil {
		a.Metrics.IncWebSocketClients()
		defer a.Metrics.DecWebSocketClients()
	}

	// Send initial personalized state immediately on connect.
	stateCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	state, _ := a.getMatchState(stateCtx, code, playerID)
	cancel()
	if initial, err := json.Marshal(state); err == nil {
		_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
		if err := conn.WriteMessage(websocket.TextMessage, initial); err != nil {
			return
		}
	}

	// Write loop: forward messages from hub + periodic ping.
	// A single goroutine owns writes to `conn` — Gorilla's docs require this.
	done := make(chan struct{})
	stop := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(wsPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case payload, ok := <-client.SendChan():
				if !ok {
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
				if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
					return
				}
			case <-ticker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			}
		}
	}()

	// Read loop: detect disconnect. A second subscribe frame is a protocol
	// violation because changing identity on an established connection would
	// make authorization ambiguous.
	for {
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}
		_ = conn.SetReadDeadline(time.Now().Add(wsReadTimeout))
		if messageType == websocket.TextMessage {
			var message struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(payload, &message) == nil && message.Type == "subscribe" {
				closePolicyViolation(conn)
				break
			}
		}
	}

	_ = conn.Close()
	close(stop)
	<-done
}
