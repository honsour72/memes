package store

import (
	"context"
	"database/sql"
	"testing"
)

func TestDeleteMemeArchivesWithoutRemovingSubmission(t *testing.T) {
	db := openStoreIntegrationDB(t, "archive_meme_test")
	ctx := context.Background()
	matchID, leaderID, playerID, roundID := seedRoundForArchiveTest(t, db, "ARCHM1")
	_ = matchID
	_ = leaderID

	var memeID string
	if err := db.QueryRow(`
		INSERT INTO memes (title, image_url, is_active)
		VALUES ('archive me', '/static/uploads/memes/archive-me.jpg', TRUE)
		RETURNING id
	`).Scan(&memeID); err != nil {
		t.Fatalf("insert meme: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO round_submissions (round_id, player_id, meme_id)
		VALUES ($1, $2, $3)
	`, roundID, playerID, memeID); err != nil {
		t.Fatalf("insert submission: %v", err)
	}

	if err := New(db).DeleteMeme(ctx, memeID); err != nil {
		t.Fatalf("archive meme: %v", err)
	}

	var active, submissionExists bool
	if err := db.QueryRow(`SELECT is_active FROM memes WHERE id = $1`, memeID).Scan(&active); err != nil {
		t.Fatalf("load archived meme: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM round_submissions WHERE round_id = $1 AND meme_id = $2)`, roundID, memeID).Scan(&submissionExists); err != nil {
		t.Fatalf("load preserved submission: %v", err)
	}
	if active {
		t.Fatal("archived meme is still active")
	}
	if !submissionExists {
		t.Fatal("archiving a meme removed its round submission")
	}
}

func TestDeleteSituationArchivesWithoutRemovingRound(t *testing.T) {
	db := openStoreIntegrationDB(t, "archive_situation_test")
	ctx := context.Background()
	_, _, _, roundID := seedRoundForArchiveTest(t, db, "ARCHS1")

	var situationID string
	if err := db.QueryRow(`SELECT situation_id FROM rounds WHERE id = $1`, roundID).Scan(&situationID); err != nil {
		t.Fatalf("load round situation: %v", err)
	}
	if err := New(db).DeleteSituation(ctx, situationID); err != nil {
		t.Fatalf("archive situation: %v", err)
	}

	var active, roundExists bool
	if err := db.QueryRow(`SELECT is_active FROM situations WHERE id = $1`, situationID).Scan(&active); err != nil {
		t.Fatalf("load archived situation: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM rounds WHERE id = $1)`, roundID).Scan(&roundExists); err != nil {
		t.Fatalf("load preserved round: %v", err)
	}
	if active {
		t.Fatal("archived situation is still active")
	}
	if !roundExists {
		t.Fatal("archiving a situation removed its round")
	}
}

func TestDeleteTagArchivesWithoutRemovingContentLinks(t *testing.T) {
	db := openStoreIntegrationDB(t, "archive_tag_test")
	ctx := context.Background()

	var tagID, memeID string
	if err := db.QueryRow(`
		INSERT INTO tags (slug, label, is_filterable)
		VALUES ('archive-tag', 'Archive tag', TRUE)
		RETURNING id
	`).Scan(&tagID); err != nil {
		t.Fatalf("insert tag: %v", err)
	}
	if err := db.QueryRow(`
		INSERT INTO memes (title, image_url, is_active)
		VALUES ('tagged meme', '/static/uploads/memes/tagged.jpg', TRUE)
		RETURNING id
	`).Scan(&memeID); err != nil {
		t.Fatalf("insert meme: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO meme_tags (meme_id, tag_id) VALUES ($1, $2)`, memeID, tagID); err != nil {
		t.Fatalf("link tag: %v", err)
	}

	s := New(db)
	if err := s.DeleteTag(ctx, tagID); err != nil {
		t.Fatalf("archive tag: %v", err)
	}

	var active, linkExists bool
	if err := db.QueryRow(`SELECT is_active FROM tags WHERE id = $1`, tagID).Scan(&active); err != nil {
		t.Fatalf("load archived tag: %v", err)
	}
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM meme_tags WHERE meme_id = $1 AND tag_id = $2)`, memeID, tagID).Scan(&linkExists); err != nil {
		t.Fatalf("load preserved tag link: %v", err)
	}
	adminTags, err := s.ListTags(ctx, ListTagsOpts{IncludeArchived: true})
	if err != nil {
		t.Fatalf("list admin tags: %v", err)
	}
	publicTags, err := s.ListTags(ctx, ListTagsOpts{FilterableOnly: true})
	if err != nil {
		t.Fatalf("list public tags: %v", err)
	}
	if active {
		t.Fatal("archived tag is still active")
	}
	if !linkExists {
		t.Fatal("archiving a tag removed its meme link")
	}
	archivedVisible := false
	for _, tag := range adminTags {
		if tag.ID == tagID {
			archivedVisible = true
		}
	}
	if !archivedVisible {
		t.Fatal("archived tag is missing from admin tags")
	}
	for _, tag := range publicTags {
		if tag.ID == tagID {
			t.Fatal("archived tag is present in public tags")
		}
	}
}

func TestReferencedMemeCannotBeHardDeleted(t *testing.T) {
	db := openStoreIntegrationDB(t, "restrict_meme_delete_test")
	_, _, playerID, roundID := seedRoundForArchiveTest(t, db, "RESTM1")

	var memeID string
	if err := db.QueryRow(`
		INSERT INTO memes (title, image_url, is_active)
		VALUES ('historical meme', '/static/uploads/memes/historical.jpg', TRUE)
		RETURNING id
	`).Scan(&memeID); err != nil {
		t.Fatalf("insert meme: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO round_submissions (round_id, player_id, meme_id) VALUES ($1, $2, $3)`, roundID, playerID, memeID); err != nil {
		t.Fatalf("insert submission: %v", err)
	}

	if _, err := db.Exec(`DELETE FROM memes WHERE id = $1`, memeID); err == nil {
		t.Fatal("hard delete of a submitted meme succeeded")
	}
}

func TestReferencedSituationCannotBeHardDeleted(t *testing.T) {
	db := openStoreIntegrationDB(t, "restrict_situation_delete_test")
	_, _, _, roundID := seedRoundForArchiveTest(t, db, "RESTS1")

	var situationID string
	if err := db.QueryRow(`SELECT situation_id FROM rounds WHERE id = $1`, roundID).Scan(&situationID); err != nil {
		t.Fatalf("load round situation: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM situations WHERE id = $1`, situationID); err == nil {
		t.Fatal("hard delete of a used situation succeeded")
	}
}

func seedRoundForArchiveTest(t *testing.T, db *sql.DB, code string) (matchID, leaderID, playerID, roundID string) {
	t.Helper()
	var situationID string
	if err := db.QueryRow(`INSERT INTO situations (text, is_active) VALUES ('archive situation', TRUE) RETURNING id`).Scan(&situationID); err != nil {
		t.Fatalf("insert situation: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO matches (code, max_players) VALUES ($1, 4) RETURNING id`, code).Scan(&matchID); err != nil {
		t.Fatalf("insert match: %v", err)
	}
	if err := db.QueryRow(`
		INSERT INTO players (match_id, display_name, session_token_hash, join_order)
		VALUES ($1, 'leader', $2, 1)
		RETURNING id
	`, matchID, []byte(code+"-leader")).Scan(&leaderID); err != nil {
		t.Fatalf("insert leader: %v", err)
	}
	if err := db.QueryRow(`
		INSERT INTO players (match_id, display_name, session_token_hash, join_order)
		VALUES ($1, 'player', $2, 2)
		RETURNING id
	`, matchID, []byte(code+"-player")).Scan(&playerID); err != nil {
		t.Fatalf("insert player: %v", err)
	}
	if err := db.QueryRow(`
		INSERT INTO rounds (match_id, round_index, leader_player_id, situation_id, status)
		VALUES ($1, 1, $2, $3, 'waiting_for_decision')
		RETURNING id
	`, matchID, leaderID, situationID).Scan(&roundID); err != nil {
		t.Fatalf("insert round: %v", err)
	}
	return matchID, leaderID, playerID, roundID
}

func TestHiddenMemesStayOutOfDealsAndRefills(t *testing.T) {
	db := openStoreIntegrationDB(t, "hidden_meme_deal_test")
	ctx := context.Background()
	st := New(db)
	matchID, _, _, _ := seedRoundForArchiveTest(t, db, "HIDE01")
	// Deliberately request more cards than are available. An unfiltered
	// query would have to return the hidden row, regardless of random order.
	if _, err := db.Exec(`
		INSERT INTO memes (title, image_url, is_active)
		VALUES ('hidden', '/hidden', FALSE), ('held', '/held', TRUE)
	`); err != nil {
		t.Fatal(err)
	}
	checkHands := func(want string) {
		t.Helper()
		var got string
		if err := db.QueryRow(`
			SELECT COALESCE(string_agg(m.title, ',' ORDER BY m.title), '')
			FROM players p JOIN memes m ON m.id = ANY(p.current_hand_meme_ids)
			WHERE p.match_id = $1
		`, matchID).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("cards in hands = %q, want %q", got, want)
		}
	}
	if err := st.DealHandsForMatch(ctx, matchID, 6); err != nil {
		t.Fatal(err)
	}
	checkHands("held")
	if _, err := db.Exec(`
		UPDATE memes SET is_active = FALSE WHERE title = 'held';
		INSERT INTO memes (title, image_url, is_active) VALUES ('new', '/new', TRUE)
	`); err != nil {
		t.Fatal(err)
	}
	if err := st.AddRandomMemeToActivePlayerHands(ctx, matchID); err != nil {
		t.Fatal(err)
	}
	checkHands("held,new")
	if err := st.DealHandsForMatch(ctx, matchID, 6); err != nil {
		t.Fatal(err)
	}
	checkHands("new")
}

func TestAdminPublishesAndHidesTaggedMeme(t *testing.T) {
	db := openStoreIntegrationDB(t, "publish_meme_test")
	var id string
	if err := db.QueryRow("SELECT id FROM tags WHERE slug='nsfw'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	st := New(db)
	ctx := context.Background()
	m, err := st.CreateMeme(ctx, CreateMemeParams{Title: "restricted", ImageURL: "/m", IsActive: true, TagIDs: []string{id}})
	if err != nil || !m.IsActive || len(m.TagIDs) != 1 {
		t.Fatalf("publish: %+v, %v", m, err)
	}
	if hand, err := st.GetRandomMemesForHand(ctx, 1, nil); err != nil || len(hand) != 0 {
		t.Fatalf("unfiltered hand: %+v, %v", hand, err)
	}
	if hand, err := st.GetRandomMemesForHand(ctx, 1, []string{id}); err != nil || len(hand) != 1 {
		t.Fatalf("restricted hand: %+v, %v", hand, err)
	}
	active := false
	m, err = st.UpdateMeme(ctx, m.ID, UpdateMemeParams{IsActive: &active})
	if err != nil || m.IsActive || len(m.TagIDs) != 1 {
		t.Fatalf("hide: %+v, %v", m, err)
	}
	if hand, err := st.GetRandomMemesForHand(ctx, 1, []string{id}); err != nil || len(hand) != 0 {
		t.Fatalf("hidden hand: %+v, %v", hand, err)
	}
	active = true
	m, err = st.UpdateMeme(ctx, m.ID, UpdateMemeParams{IsActive: &active, TagIDs: []string{}})
	if err != nil || !m.IsActive || len(m.TagIDs) != 0 {
		t.Fatalf("restore: %+v, %v", m, err)
	}
}
