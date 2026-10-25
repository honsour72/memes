package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"memes-backend/internal/migrate"
	"memes-backend/migrations"
)

type multiplayerTestPlayer struct {
	ID    string
	Name  string
	Token string
}

func TestMultiplayerAPIRoundFlow(t *testing.T) {
	tests := []struct {
		name       string
		schema     string
		winnerMode string
	}{
		{name: "leader chooses the winner", schema: "multiplayer_leader_api_test", winnerMode: "leader_only"},
		{name: "participants vote for the winner", schema: "multiplayer_vote_api_test", winnerMode: "vote_only"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openMultiplayerIntegrationDB(t, tt.schema)
			seedMultiplayerContent(t, db)

			server := httptest.NewServer(NewAppWithGame(db).Handler())
			t.Cleanup(server.Close)

			host, participants, code := createFullMatch(t, server.Client(), server.URL, tt.winnerMode)
			matchURL := server.URL + apiV1Prefix + "/matches/" + code
			doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/start", host.Token, nil, http.StatusOK, nil)
			started := fetchMultiplayerState(t, server.Client(), matchURL, "")
			if started.Match.RoundTimeLimitSeconds != 60 || started.CurrentRound == nil || started.CurrentRound.DeadlineAt == nil {
				t.Fatalf("default round timer missing: %+v", started)
			}
			remaining := started.CurrentRound.DeadlineAt.Sub(started.ServerTime)
			if remaining < 55*time.Second || remaining > 60*time.Second {
				t.Fatalf("initial remaining time = %s, want about 60s", remaining)
			}
			// A soft deadline must not reject late submissions, votes or leader picks.
			if _, err := db.Exec(`UPDATE rounds SET started_at = now() - interval '2 minutes' WHERE id = $1`, started.CurrentRound.ID); err != nil {
				t.Fatal(err)
			}
			expired := fetchMultiplayerState(t, server.Client(), matchURL, "")
			if expired.CurrentRound.DeadlineAt == nil || !expired.CurrentRound.DeadlineAt.Before(expired.ServerTime) {
				t.Fatalf("expected an expired soft timer: %+v", expired.CurrentRound)
			}

			submittedMemeIDs := make(map[string]string, len(participants))
			for i := range participants {
				state := fetchMultiplayerState(t, server.Client(), matchURL, participants[i].Token)
				if state.CurrentRound == nil {
					t.Fatal("current round is missing after match start")
				}
				if len(state.MyHand) != 3 {
					t.Fatalf("player %q hand size = %d, want 3", participants[i].Name, len(state.MyHand))
				}
				playedMemeID := state.MyHand[0].ID
				rejectedMemeID := state.MyHand[1].ID
				doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/rounds/current/submit", participants[i].Token, map[string]string{
					"memeId": playedMemeID,
				}, http.StatusOK, nil)
				submittedMemeIDs[participants[i].ID] = playedMemeID
				if i == 0 {
					var conflict errorResponse
					doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/rounds/current/submit", participants[i].Token, map[string]string{
						"memeId": rejectedMemeID,
					}, http.StatusConflict, &conflict)
					if conflict.Code != "already_submitted" {
						t.Fatalf("second submit code for %q = %q, want already_submitted", participants[i].Name, conflict.Code)
					}
				}

				publicState := fetchMultiplayerState(t, server.Client(), matchURL, "")
				if publicState.CurrentRound == nil {
					t.Fatal("public current round is missing after submission")
				}
				if len(publicState.CurrentRound.Submissions) != i+1 {
					t.Fatalf("public submissions after %q = %d, want %d", participants[i].Name, len(publicState.CurrentRound.Submissions), i+1)
				}
				assertNamedSubmission(t, publicState.CurrentRound.Submissions, participants[i], playedMemeID)
				if publicState.MyHand != nil {
					t.Fatalf("public state exposed a private hand: %#v", publicState.MyHand)
				}

				personalState := fetchMultiplayerState(t, server.Client(), matchURL, participants[i].Token)
				if personalState.CurrentRound == nil || !personalState.CurrentRound.HasSubmitted || personalState.CurrentRound.MySubmission == nil {
					t.Fatalf("player %q submission state = %#v", participants[i].Name, personalState.CurrentRound)
				}
				if personalState.CurrentRound.MySubmission.Meme.ID != playedMemeID {
					t.Fatalf("player %q own submission meme = %q, want %q", participants[i].Name, personalState.CurrentRound.MySubmission.Meme.ID, playedMemeID)
				}
				if len(personalState.MyHand) != 2 {
					t.Fatalf("player %q remaining hand size = %d, want 2", participants[i].Name, len(personalState.MyHand))
				}
				rejectedMemeStillInHand := false
				for _, meme := range personalState.MyHand {
					if meme.ID == playedMemeID {
						t.Fatalf("player %q still has submitted meme %q in hand", participants[i].Name, playedMemeID)
					}
					if meme.ID == rejectedMemeID {
						rejectedMemeStillInHand = true
					}
				}
				if i == 0 && !rejectedMemeStillInHand {
					t.Fatalf("player %q lost rejected meme %q", participants[i].Name, rejectedMemeID)
				}
			}

			hostState := fetchMultiplayerState(t, server.Client(), matchURL, host.Token)
			if hostState.CurrentRound == nil || hostState.CurrentRound.Status != "waiting_for_decision" {
				t.Fatalf("round status after submissions = %#v, want waiting_for_decision", hostState.CurrentRound)
			}
			if len(hostState.CurrentRound.Submissions) != len(participants) {
				t.Fatalf("named submissions = %d, want %d", len(hostState.CurrentRound.Submissions), len(participants))
			}
			for _, participant := range participants {
				assertNamedSubmission(t, hostState.CurrentRound.Submissions, participant, submittedMemeIDs[participant.ID])
			}

			participantStates := make([]MatchState, len(participants))
			for i := range participants {
				participantStates[i] = fetchMultiplayerState(t, server.Client(), matchURL, participants[i].Token)
				if participantStates[i].CurrentRound == nil || participantStates[i].CurrentRound.MySubmission == nil {
					t.Fatalf("player %q cannot identify their own submission", participants[i].Name)
				}
			}

			switch tt.winnerMode {
			case "leader_only":
				if !hostState.CurrentRound.CanLeaderPick {
					t.Error("host cannot pick in leader_only mode")
				}
				if participantStates[0].CurrentRound.CanVote {
					t.Error("participant can vote in leader_only state")
				}

				// A hidden/direct API call must not bypass the configured mode.
				doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/rounds/current/vote", participants[0].Token, map[string]string{
					"submissionId": participantStates[1].CurrentRound.MySubmission.ID,
				}, http.StatusForbidden, nil)
				assertWaitingForDecision(t, server.Client(), matchURL, host.Token)

				doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/rounds/current/leader-pick", host.Token, map[string][]string{
					"submissionIds": {hostState.CurrentRound.Submissions[0].ID},
				}, http.StatusOK, nil)

			case "vote_only":
				if hostState.CurrentRound.CanLeaderPick {
					t.Error("host can pick in vote_only state")
				}
				if !participantStates[0].CurrentRound.CanVote {
					t.Error("participant cannot vote in vote_only state")
				}

				// A hidden/direct API call must not bypass the configured mode.
				doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/rounds/current/leader-pick", host.Token, map[string][]string{
					"submissionIds": {hostState.CurrentRound.Submissions[0].ID},
				}, http.StatusForbidden, nil)
				assertWaitingForDecision(t, server.Client(), matchURL, host.Token)

				// Alice and Bob vote for each other; Cara breaks the tie in Alice's favour.
				voteTargets := []string{
					participantStates[1].CurrentRound.MySubmission.ID,
					participantStates[0].CurrentRound.MySubmission.ID,
					participantStates[0].CurrentRound.MySubmission.ID,
				}
				for i := range participants {
					doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/rounds/current/vote", participants[i].Token, map[string]string{
						"submissionId": voteTargets[i],
					}, http.StatusOK, nil)
				}
			}

			finalState := fetchMultiplayerState(t, server.Client(), matchURL, host.Token)
			if finalState.Match.Status != "completed" {
				t.Fatalf("match status = %q, want completed", finalState.Match.Status)
			}
			if finalState.CurrentRound != nil {
				t.Fatalf("completed match still has a current round: %#v", finalState.CurrentRound)
			}

			winnerID := assertSingleScoredWinner(t, finalState)
			if tt.winnerMode == "vote_only" && winnerID != participants[0].ID {
				t.Fatalf("vote winner = %q, want Alice %q", winnerID, participants[0].ID)
			}

			var history roundHistoryResponse
			doMultiplayerAPIRequest(t, server.Client(), http.MethodGet, matchURL+"/rounds/history", "", nil, http.StatusOK, &history)
			if len(history.Rounds) != 1 {
				t.Fatalf("round history length = %d, want 1", len(history.Rounds))
			}
			historyWinnerID := ""
			for _, submission := range history.Rounds[0].Submissions {
				if submission.IsWinner {
					if historyWinnerID != "" {
						t.Fatal("round history contains more than one winner")
					}
					historyWinnerID = submission.PlayerID
				}
			}
			if historyWinnerID != winnerID {
				t.Fatalf("history winner = %q, scored winner = %q", historyWinnerID, winnerID)
			}
		})
	}
}

func TestMatchRoundTimerPersistsCustomDurationOrDisabledSetting(t *testing.T) {
	db := openMultiplayerIntegrationDB(t, "custom_round_timer_test")
	server := httptest.NewServer(NewAppWithGame(db).Handler())
	t.Cleanup(server.Close)
	for _, seconds := range []int{0, 90} {
		t.Run(fmt.Sprint(seconds), func(t *testing.T) {
			var created playerSessionResponse
			doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, server.URL+apiV1Prefix+"/matches", "", map[string]any{
				"displayName": "Host", "maxPlayers": 2, "cardHandSize": 3,
				"limitType": "situations", "situationLimit": 5, "situationTagMode": "any",
				"roundTimeLimitSeconds": seconds,
			}, http.StatusCreated, &created)
			state := fetchMultiplayerState(t, server.Client(), server.URL+apiV1Prefix+"/matches/"+created.Match.Code, "")
			if created.Match.RoundTimeLimitSeconds != seconds || state.Match.RoundTimeLimitSeconds != seconds {
				t.Fatalf("timer setting was not persisted: created=%d stored=%d want=%d", created.Match.RoundTimeLimitSeconds, state.Match.RoundTimeLimitSeconds, seconds)
			}
		})
	}
}

func TestMultiplayerAPISkipRoundPreservesPartialSubmissionWithoutWinner(t *testing.T) {
	db := openMultiplayerIntegrationDB(t, "multiplayer_skip_api_test")
	seedMultiplayerContent(t, db)
	if _, err := db.Exec(`INSERT INTO situations (text, is_active) VALUES ('Second integration situation', TRUE)`); err != nil {
		t.Fatalf("seed second situation: %v", err)
	}

	server := httptest.NewServer(NewAppWithGame(db).Handler())
	t.Cleanup(server.Close)

	host, participants, code := createFullMatchWithSituationLimit(t, server.Client(), server.URL, "leader_only", 2)
	matchURL := server.URL + apiV1Prefix + "/matches/" + code
	doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/start", host.Token, nil, http.StatusOK, nil)

	aliceBefore := fetchMultiplayerState(t, server.Client(), matchURL, participants[0].Token)
	if aliceBefore.CurrentRound == nil || len(aliceBefore.MyHand) != 3 {
		t.Fatalf("Alice before skip = %#v", aliceBefore)
	}
	playedMemeID := aliceBefore.MyHand[0].ID
	doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/rounds/current/submit", participants[0].Token, map[string]string{
		"memeId": playedMemeID,
	}, http.StatusOK, nil)
	doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, matchURL+"/rounds/current/skip", host.Token, nil, http.StatusOK, nil)

	after := fetchMultiplayerState(t, server.Client(), matchURL, host.Token)
	if after.CurrentRound == nil || after.CurrentRound.RoundIndex != 2 {
		t.Fatalf("round after skip = %#v, want round 2", after.CurrentRound)
	}
	if after.LastRound == nil || !after.LastRound.IsSkipped || len(after.LastRound.WinnerNames) != 0 {
		t.Fatalf("lastRound after skip = %#v", after.LastRound)
	}
	for _, player := range after.Players {
		if player.Score != 0 {
			t.Fatalf("player %q score after skip = %d, want 0", player.DisplayName, player.Score)
		}
	}

	var history roundHistoryResponse
	doMultiplayerAPIRequest(t, server.Client(), http.MethodGet, matchURL+"/rounds/history", "", nil, http.StatusOK, &history)
	if len(history.Rounds) != 1 || !history.Rounds[0].IsSkipped {
		t.Fatalf("skip history = %#v, want one skipped round", history.Rounds)
	}
	if len(history.Rounds[0].Submissions) != 1 {
		t.Fatalf("skipped submissions = %#v, want one", history.Rounds[0].Submissions)
	}
	submission := history.Rounds[0].Submissions[0]
	if submission.PlayerID != participants[0].ID || submission.PlayerName != participants[0].Name || submission.Meme.ID != playedMemeID || submission.IsWinner {
		t.Fatalf("preserved skipped submission = %#v", submission)
	}
}

func assertNamedSubmission(t *testing.T, submissions []MatchStateSubmission, player multiplayerTestPlayer, memeID string) {
	t.Helper()
	for _, submission := range submissions {
		if submission.PlayerID != player.ID {
			continue
		}
		if submission.PlayerName != player.Name || submission.Meme.ID != memeID {
			t.Fatalf("submission for %q = %#v, want meme %q", player.Name, submission, memeID)
		}
		return
	}
	t.Fatalf("submission for %q (%s) is missing: %#v", player.Name, player.ID, submissions)
}

func openMultiplayerIntegrationDB(t *testing.T, schema string) *sql.DB {
	t.Helper()
	baseDSN := os.Getenv("TEST_DATABASE_URL")
	if baseDSN == "" {
		t.Skip("set TEST_DATABASE_URL to run multiplayer API integration tests")
	}

	adminDB, err := sql.Open("pgx", baseDSN)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	if _, err := adminDB.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); err != nil {
		_ = adminDB.Close()
		t.Fatalf("drop stale test schema: %v", err)
	}
	if _, err := adminDB.Exec(`CREATE SCHEMA ` + schema); err != nil {
		_ = adminDB.Close()
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
		_ = adminDB.Close()
	})

	schemaDSN, err := url.Parse(baseDSN)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	query := schemaDSN.Query()
	query.Set("search_path", schema+",public")
	schemaDSN.RawQuery = query.Encode()

	db, err := sql.Open("pgx", schemaDSN.String())
	if err != nil {
		t.Fatalf("open schema database: %v", err)
	}
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(12)
	t.Cleanup(func() { _ = db.Close() })

	if err := migrate.Apply(context.Background(), db, migrations.FS, nil); err != nil {
		t.Fatalf("apply baseline migration: %v", err)
	}
	return db
}

func seedMultiplayerContent(t *testing.T, db *sql.DB) {
	t.Helper()
	for i := 1; i <= 12; i++ {
		if _, err := db.Exec(`INSERT INTO memes (title, image_url, is_active) VALUES ($1, $2, TRUE)`,
			fmt.Sprintf("Test meme %02d", i), fmt.Sprintf("/test/meme-%02d.png", i)); err != nil {
			t.Fatalf("seed meme %d: %v", i, err)
		}
	}
	if _, err := db.Exec(`INSERT INTO situations (text, is_active) VALUES ('Integration test situation', TRUE)`); err != nil {
		t.Fatalf("seed situation: %v", err)
	}
}

func createFullMatch(t *testing.T, client *http.Client, serverURL, winnerMode string) (multiplayerTestPlayer, []multiplayerTestPlayer, string) {
	return createFullMatchWithSituationLimit(t, client, serverURL, winnerMode, 1)
}

func createFullMatchWithSituationLimit(t *testing.T, client *http.Client, serverURL, winnerMode string, limit int) (multiplayerTestPlayer, []multiplayerTestPlayer, string) {
	t.Helper()
	var created playerSessionResponse
	doMultiplayerAPIRequest(t, client, http.MethodPost, serverURL+apiV1Prefix+"/matches", "", createMatchRequest{
		DisplayName:      "Host",
		MaxPlayers:       4,
		CardHandSize:     3,
		LimitType:        "situations",
		SituationLimit:   &limit,
		WinnerMode:       winnerMode,
		SituationTagMode: "any",
	}, http.StatusCreated, &created)

	host := multiplayerTestPlayer{ID: created.Player.ID, Name: created.Player.DisplayName, Token: created.PlayerToken}
	participants := make([]multiplayerTestPlayer, 0, 3)
	for _, name := range []string{"Alice", "Bob", "Cara"} {
		var joined playerSessionResponse
		doMultiplayerAPIRequest(t, client, http.MethodPost,
			serverURL+apiV1Prefix+"/matches/"+created.Match.Code+"/join", "", joinMatchRequest{DisplayName: name}, http.StatusCreated, &joined)
		participants = append(participants, multiplayerTestPlayer{ID: joined.Player.ID, Name: name, Token: joined.PlayerToken})
	}
	return host, participants, created.Match.Code
}

func fetchMultiplayerState(t *testing.T, client *http.Client, matchURL, token string) MatchState {
	t.Helper()
	var state MatchState
	doMultiplayerAPIRequest(t, client, http.MethodGet, matchURL, token, nil, http.StatusOK, &state)
	return state
}

func assertWaitingForDecision(t *testing.T, client *http.Client, matchURL, token string) {
	t.Helper()
	state := fetchMultiplayerState(t, client, matchURL, token)
	if state.Match.Status != "in_progress" || state.CurrentRound == nil || state.CurrentRound.Status != "waiting_for_decision" {
		t.Fatalf("rejected action changed the match: %#v", state)
	}
	for _, player := range state.Players {
		if player.Score != 0 {
			t.Fatalf("rejected action changed player %q score to %d", player.DisplayName, player.Score)
		}
	}
}

func assertSingleScoredWinner(t *testing.T, state MatchState) string {
	t.Helper()
	winnerID := ""
	for _, player := range state.Players {
		if player.Score == 1 {
			if winnerID != "" {
				t.Fatal("more than one player has a winning score")
			}
			winnerID = player.ID
		} else if player.Score != 0 {
			t.Fatalf("player %q has unexpected score %d", player.DisplayName, player.Score)
		}
	}
	if winnerID == "" {
		t.Fatal("no player has a winning score")
	}
	return winnerID
}

func doMultiplayerAPIRequest(t *testing.T, client *http.Client, method, requestURL, token string, requestBody any, wantStatus int, responseBody any) {
	t.Helper()
	var body io.Reader
	if requestBody != nil {
		payload, err := json.Marshal(requestBody)
		if err != nil {
			t.Fatalf("marshal %s %s body: %v", method, requestURL, err)
		}
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, requestURL, body)
	if err != nil {
		t.Fatalf("build %s %s request: %v", method, requestURL, err)
	}
	if requestBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("perform %s %s request: %v", method, requestURL, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s response: %v", method, requestURL, err)
	}
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s %s status = %d, want %d; body: %s", method, requestURL, resp.StatusCode, wantStatus, payload)
	}
	if responseBody != nil {
		if err := json.Unmarshal(payload, responseBody); err != nil {
			t.Fatalf("decode %s %s response: %v; body: %s", method, requestURL, err, payload)
		}
	}
}
