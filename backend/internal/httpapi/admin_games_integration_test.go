package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdminSituationVisibility(t *testing.T) {
	db := openMultiplayerIntegrationDB(t, "admin_situation_test")
	server := httptest.NewServer(NewAppWithGame(db).WithAdmin(nil, "staff", "", "", "").Handler())
	t.Cleanup(server.Close)
	url := server.URL + apiV1Prefix + "/admin/situations"
	var tagID string
	if err := db.QueryRow("SELECT id FROM tags WHERE slug='nsfw'").Scan(&tagID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		active bool
	}{
		{"active", true}, {"hidden", false}, {"omitted", false},
	} {
		body := map[string]any{"text": tc.name, "tagIds": []string{tagID}}
		if tc.name != "omitted" {
			body["isActive"] = tc.active
		}
		var response struct{ Situation adminSituationDTO }
		doMultiplayerAPIRequest(t, server.Client(), http.MethodPost, url, "staff", body, 201, &response)
		s := response.Situation
		if s.IsActive != tc.active || len(s.TagIDs) != 1 || s.TagIDs[0] != tagID {
			t.Fatalf("create %s: %+v", tc.name, s)
		}
	}
	var list struct{ Situations []adminSituationDTO }
	doMultiplayerAPIRequest(t, server.Client(), http.MethodGet, url+"?status=active", "staff", nil, 200, &list)
	if len(list.Situations) != 1 || list.Situations[0].Text != "active" {
		t.Fatalf("active list: %+v", list)
	}
}

func TestAdminGamesAndCatalog(t *testing.T) {
	db := openMultiplayerIntegrationDB(t, "admin_games_test")
	server := httptest.NewServer(NewAppWithGame(db).WithAdmin(nil, "staff", "", "", "").Handler())
	t.Cleanup(server.Close)
	get := func(path, token string, status int, out any) {
		t.Helper()
		doMultiplayerAPIRequest(t, server.Client(), http.MethodGet, server.URL+apiV1Prefix+"/admin/"+path, token, nil, status, out)
	}
	get("games", "", 401, nil)
	get("games?period=40", "staff", 400, nil)
	get("games?status=bad", "staff", 400, nil)
	get("memes?status=no", "staff", 400, nil)
	get("situations?offset=-1", "staff", 400, nil)
	_, err := db.Exec(`
		INSERT INTO matches(code,status,max_players,game_started_at)
		VALUES ('FINISHED','completed',3,now()-interval '10 minutes'),
		('PREVIOUS','completed',5,now()-interval '20 days 5 minutes'),
		('PLAYING','in_progress',4,now()), ('LOBBY','waiting_for_players',3,NULL);
		INSERT INTO players(match_id,display_name,join_order,session_token_hash)
		SELECT id, 'player', n, convert_to(code||n, 'UTF8') FROM matches CROSS JOIN generate_series(1,3) n;
		INSERT INTO situations(text,is_active) VALUES ('rated',true),('skipped',false),('old',true),('few',true);
		INSERT INTO rounds(match_id,round_index,leader_player_id,situation_id,status,ended_at)
		SELECT m.id, row_number() over(partition by m.id order by s.text), p.id,s.id,'completed',
		now() - CASE WHEN m.code='PREVIOUS' THEN interval '20 days' ELSE interval '0 days' END
		FROM matches m JOIN players p ON p.match_id=m.id AND p.join_order=1 CROSS JOIN situations s
		WHERE (m.code='FINISHED' AND s.text<>'old') OR (m.code='PREVIOUS' AND s.text='old');
		INSERT INTO game_events (match_id,round_id,event_type)
		SELECT r.match_id,r.id,'round_skipped' FROM rounds r JOIN situations s ON s.id=r.situation_id WHERE s.text='skipped';
		INSERT INTO memes(title,image_url,is_active) VALUES ('one','/1',true),('two','/2',false);
		INSERT INTO meme_tags SELECT m.id,t.id FROM memes m CROSS JOIN tags t WHERE m.title='one' AND t.slug='cnb-tech';
		INSERT INTO memes(title,image_url) SELECT 'other','/3' FROM generate_series(1,501);
		INSERT INTO round_submissions(round_id,player_id,meme_id)
		SELECT r.id,p.id,m.id FROM rounds r JOIN players p ON p.match_id=r.match_id
		JOIN memes m ON (p.join_order=2 AND m.title='one') OR (p.join_order=3 AND m.title='two');
		INSERT INTO round_winners(round_id,player_id)
		SELECT rs.round_id,rs.player_id FROM round_submissions rs JOIN rounds r ON r.id=rs.round_id
		JOIN situations s ON s.id=r.situation_id WHERE s.text='rated';
		INSERT INTO situation_ratings (situation_id,match_id,player_id,rating)
		SELECT r.situation_id,r.match_id,p.id,p.join_order+2 FROM rounds r JOIN players p ON p.match_id=r.match_id
		JOIN situations s ON s.id=r.situation_id WHERE s.text<>'few' OR p.join_order<3;`)
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Total int
		Memes []adminMemeDTO
	}
	get("memes?status=active&q=CNB&limit=1", "staff", 200, &page)
	if page.Total != 1 || len(page.Memes) != 1 || !page.Memes[0].IsActive {
		t.Fatalf("active filter: %+v", page)
	}
	get("memes?status=hidden&limit=2&offset=2", "staff", 200, &page)
	if page.Total != 502 || len(page.Memes) != 2 {
		t.Fatalf("pagination: %+v", page)
	}
	var result struct {
		Completed, Waiting, InProgress, Total int
		AvgPlayers, AvgSeconds, AvgRounds     float64
		Games                                 []struct{ Code string }
		Memes                                 []struct{ Wins, Played int }
		Rated, Frequent                       []struct {
			Text            string
			Ratings, Played int
			Rating          float64
		}
	}
	get("games?period=7&q=fini", "staff", 200, &result)
	if result.Total != 1 || len(result.Games) != 1 || result.Games[0].Code != "FINISHED" ||
		result.Waiting != 1 || result.InProgress != 1 || result.Completed != 1 || result.AvgPlayers != 3 || result.AvgSeconds != 600 || result.AvgRounds != 3 {
		t.Fatalf("summary/list: %+v", result)
	}
	if len(result.Memes) != 2 || result.Memes[0].Wins != 1 || result.Memes[1].Wins != 1 || result.Memes[0].Played != 2 ||
		len(result.Frequent) != 2 || result.Frequent[0].Played != 1 || len(result.Rated) != 1 || result.Rated[0].Text != "rated" || result.Rated[0].Ratings != 3 || result.Rated[0].Rating != 4 {
		t.Fatalf("rankings: %+v", result)
	}
	get("games?period=30&status=completed&offset=1&limit=1", "staff", 200, &result)
	if result.Completed != 2 || result.AvgPlayers != 4 || result.Total != 2 || len(result.Games) != 1 || result.Games[0].Code != "PREVIOUS" {
		t.Fatalf("older games: %+v", result)
	}
}
