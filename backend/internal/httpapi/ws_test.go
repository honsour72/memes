package httpapi

import (
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/websocket"
)

func TestWSResolve(t *testing.T) {
	t.Run("table", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()
		app := NewAppWithGame(db)
		playerID, authErr := app.resolveWSSubscription(t.Context(), "ROOM", wsSubscribeRequest{Type: "subscribe", Mode: "table"})
		if authErr != nil || playerID != "" {
			t.Fatalf("table subscription: playerID=%q authErr=%+v", playerID, authErr)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("table subscription touched database: %v", err)
		}
	})

	t.Run("authenticated player", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()
		raw, hash := mustPlayerSession(t)
		expectMatchByCode(mock, "ROOM", "match-1", "host-1", "in_progress")
		expectPlayerByToken(mock, hash, "player-1", "match-1", true)
		app := NewAppWithGame(db)
		playerID, authErr := app.resolveWSSubscription(t.Context(), "ROOM", wsSubscribeRequest{Type: "subscribe", Mode: "player", Token: raw})
		if authErr != nil || playerID != "player-1" {
			t.Fatalf("player subscription: playerID=%q authErr=%+v", playerID, authErr)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("expectations: %v", err)
		}
	})

	for _, request := range []wsSubscribeRequest{
		{Type: "other", Mode: "table"},
		{Type: "subscribe", Mode: "unknown"},
		{Type: "subscribe", Mode: "player"},
		{Type: "subscribe", Mode: "table", Token: "must-not-be-present"},
	} {
		t.Run(request.Type+"/"+request.Mode, func(t *testing.T) {
			db, _, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
			defer db.Close()
			app := NewAppWithGame(db)
			if _, authErr := app.resolveWSSubscription(t.Context(), "ROOM", request); authErr == nil {
				t.Fatalf("resolve accepted malformed subscription: %+v", request)
			}
		})
	}
}

func TestWSSubscribeWaitsForFrame(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	app := NewAppWithGame(db)
	expectWSRoomExists(mock)
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	conn := dialWS(t, server.URL, "/api/v1/ws/match/ROOM?playerId=victim-player")
	defer conn.Close()
	if count := wsClientCount(app.Hub, "ROOM"); count != 0 {
		t.Fatalf("hub subscribed before authentication: %d clients", count)
	}
	_ = conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("server sent state before subscribe frame")
	} else if netErr, ok := err.(net.Error); !ok || !netErr.Timeout() {
		t.Fatalf("read before subscribe: got %v, want timeout", err)
	}
}

func TestWSSubscribeTableGetsPublicState(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	expectWSRoomExists(mock)
	expectPublicWSState(mock)
	app := NewAppWithGame(db)
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	conn := dialWS(t, server.URL, "/api/v1/ws/match/ROOM?playerId=victim-player")
	defer conn.Close()
	writeWSJSON(t, conn, wsSubscribeRequest{Type: "subscribe", Mode: "table"})
	body := readWSState(t, conn)
	if _, exposed := body["myHand"]; exposed {
		t.Fatalf("table subscription exposed myHand: %+v", body)
	}
	if count := wsClientCount(app.Hub, "ROOM"); count != 1 {
		t.Fatalf("authenticated table subscription: got %d clients, want 1", count)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestWSSubscribePlayerGetsOnlyOwnHand(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	raw, hash := mustPlayerSession(t)
	expectWSRoomExists(mock)
	expectMatchByCode(mock, "ROOM", "match-1", "host-1", "in_progress")
	expectPlayerByToken(mock, hash, "player-1", "match-1", true)
	expectPlayerWSState(mock)
	app := NewAppWithGame(db)
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	conn := dialWS(t, server.URL, "/api/v1/ws/match/ROOM")
	defer conn.Close()
	writeWSJSON(t, conn, wsSubscribeRequest{Type: "subscribe", Mode: "player", Token: raw})
	body := readWSState(t, conn)
	var hand []MatchStateMeme
	if err := json.Unmarshal(body["myHand"], &hand); err != nil {
		t.Fatalf("decode myHand: %v; body=%+v", err, body)
	}
	if len(hand) != 1 || hand[0].ID != "own-meme" {
		t.Fatalf("myHand: got %+v, want own-meme", hand)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestWSRejectsInvalidTokenBeforeHubSubscribe(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	expectWSRoomExists(mock)
	app := NewAppWithGame(db)
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	conn := dialWS(t, server.URL, "/api/v1/ws/match/ROOM")
	defer conn.Close()
	writeWSJSON(t, conn, wsSubscribeRequest{Type: "subscribe", Mode: "player", Token: "invalid"})
	assertWSCloseCode(t, conn, websocket.ClosePolicyViolation)
	if count := wsClientCount(app.Hub, "ROOM"); count != 0 {
		t.Fatalf("invalid token reached hub: %d clients", count)
	}
}

func TestWSRejectsOversizedSubscribeFrame(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	expectWSRoomExists(mock)
	app := NewAppWithGame(db)
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	conn := dialWS(t, server.URL, "/api/v1/ws/match/ROOM")
	defer conn.Close()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(strings.Repeat("x", 5<<10))); err != nil {
		t.Fatalf("write oversized frame: %v", err)
	}
	assertWSCloseCode(t, conn, websocket.CloseMessageTooBig)
	if count := wsClientCount(app.Hub, "ROOM"); count != 0 {
		t.Fatalf("oversized frame reached hub: %d clients", count)
	}
}

func TestWSRejectsMissingSubscribeFrame(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	expectWSRoomExists(mock)
	app := NewAppWithGame(db)
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	conn := dialWS(t, server.URL, "/api/v1/ws/match/ROOM")
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(7 * time.Second))
	assertWSCloseCode(t, conn, websocket.ClosePolicyViolation)
	if count := wsClientCount(app.Hub, "ROOM"); count != 0 {
		t.Fatalf("connection without subscribe frame reached hub: %d clients", count)
	}
}

func TestWSRejectsSecondSubscribeFrame(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	expectWSRoomExists(mock)
	expectPublicWSState(mock)
	app := NewAppWithGame(db)
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	conn := dialWS(t, server.URL, "/api/v1/ws/match/ROOM")
	defer conn.Close()
	subscribe := wsSubscribeRequest{Type: "subscribe", Mode: "table"}
	writeWSJSON(t, conn, subscribe)
	_ = readWSState(t, conn)
	writeWSJSON(t, conn, subscribe)
	assertWSCloseCode(t, conn, websocket.ClosePolicyViolation)
}

func TestMatchHubBroadcastDoesNotSendAfterConcurrentUnsubscribe(t *testing.T) {
	hub := NewMatchHub()
	client := hub.Subscribe("ROOM", "player-1")
	builderStarted := make(chan struct{})
	releaseBuilder := make(chan struct{})
	done := make(chan any, 1)

	go func() {
		defer func() {
			done <- recover()
		}()
		hub.BroadcastToMatch("ROOM", func(string) []byte {
			close(builderStarted)
			<-releaseBuilder
			return []byte(`{"ok":true}`)
		})
	}()

	<-builderStarted
	client.Unsubscribe()
	close(releaseBuilder)

	if recovered := <-done; recovered != nil {
		t.Fatalf("broadcast panicked after concurrent unsubscribe: %v", recovered)
	}
}

func TestWSUnknownRoomHandshakeIsRateLimited(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	app := NewAppWithGame(db)
	app.RoomProbeLimiter = newFailureLimiter(2, time.Minute, 15*time.Minute, time.Now)
	server := httptest.NewServer(app.Handler())
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws/match/UNKNOWN"

	for i, want := range []int{http.StatusNotFound, http.StatusNotFound, http.StatusTooManyRequests} {
		if i < 2 {
			mock.ExpectQuery(`FROM matches WHERE code = \$1`).
				WithArgs("UNKNOWN").
				WillReturnError(sql.ErrNoRows)
		}
		conn, response, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if conn != nil {
			_ = conn.Close()
		}
		if err == nil {
			t.Fatalf("unknown room attempt %d unexpectedly upgraded", i+1)
		}
		if response == nil || response.StatusCode != want {
			status := 0
			if response != nil {
				status = response.StatusCode
				_ = response.Body.Close()
			}
			t.Fatalf("unknown room attempt %d status = %d, want %d (err=%v)", i+1, status, want, err)
		}
		_ = response.Body.Close()
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("rate-limited websocket touched database: %v", err)
	}
}

func dialWS(t *testing.T, serverURL, path string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(serverURL, "http") + path
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", wsURL, err)
	}
	return conn
}

func writeWSJSON(t *testing.T, conn *websocket.Conn, value any) {
	t.Helper()
	if err := conn.WriteJSON(value); err != nil {
		t.Fatalf("write websocket JSON: %v", err)
	}
}

func readWSState(t *testing.T, conn *websocket.Conn) map[string]json.RawMessage {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read websocket state: %v", err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(payload, &body); err != nil {
		t.Fatalf("decode websocket state: %v; payload=%q", err, payload)
	}
	return body
}

func assertWSCloseCode(t *testing.T, conn *websocket.Conn, code int) {
	t.Helper()
	_, _, err := conn.ReadMessage()
	if err == nil {
		t.Fatalf("websocket remained open, want close code %d", code)
	}
	if !websocket.IsCloseError(err, code) {
		t.Fatalf("websocket close: got %v, want code %d", err, code)
	}
}

func wsClientCount(hub *MatchHub, code string) int {
	hub.mu.RLock()
	defer hub.mu.RUnlock()
	return len(hub.clients[code])
}

func expectPublicWSState(mock sqlmock.Sqlmock) {
	expectMatchByCode(mock, "ROOM", "match-1", "host-1", "waiting_for_players")
	mock.ExpectQuery(`FROM players WHERE match_id = \$1 ORDER BY join_order`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}))
	mock.ExpectQuery(`FROM rounds r`).WithArgs("match-1").WillReturnError(sql.ErrNoRows)
}

func expectWSRoomExists(mock sqlmock.Sqlmock) {
	expectMatchByCode(mock, "ROOM", "match-1", "host-1", "waiting_for_players")
}

func expectPlayerWSState(mock sqlmock.Sqlmock) {
	expectMatchByCode(mock, "ROOM", "match-1", "host-1", "in_progress")
	mock.ExpectQuery(`FROM players WHERE match_id = \$1 ORDER BY join_order`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "match_id", "display_name", "join_order", "score", "is_active", "current_hand_meme_ids", "created_at",
		}).AddRow("player-1", "match-1", "Player", 1, 0, true, "{own-meme}", time.Now()))
	expectCurrentRound(mock, "match-1", "leader-2", "waiting_for_submissions")
	mock.ExpectQuery(`FROM round_submissions rs`).
		WithArgs("round-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "round_id", "player_id", "meme_id", "submitted_at", "display_name", "title", "image_url",
		}))
	mock.ExpectQuery(`SELECT DISTINCT rs.meme_id`).
		WithArgs("match-1").
		WillReturnRows(sqlmock.NewRows([]string{"meme_id"}))
	mock.ExpectQuery(`SELECT id, title, image_url FROM memes WHERE id = \$1`).
		WithArgs("own-meme").
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "image_url"}).AddRow("own-meme", "Own", "/own.jpg"))
}
