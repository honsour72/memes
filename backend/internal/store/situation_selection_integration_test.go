package store

import (
	"context"
	"testing"
)

func TestSituationTagFailureRollsBackPublication(t *testing.T) {
	db := openStoreIntegrationDB(t, "situation_publish_test")
	ctx := context.Background()
	st := New(db)
	var tagID string
	if err := db.QueryRow("SELECT id FROM tags WHERE slug='cnb-tech'").Scan(&tagID); err != nil {
		t.Fatal(err)
	}
	draft, err := st.CreateSituation(ctx, CreateSituationParams{Text: "draft"})
	if err != nil {
		t.Fatal(err)
	}
	// Force a database error after tag validation and the situation write.
	if _, err := db.Exec("ALTER TABLE situation_tags ADD CONSTRAINT reject_tags CHECK (false)"); err != nil {
		t.Fatal(err)
	}
	ids := []string{tagID}
	if _, err := st.CreateSituation(ctx, CreateSituationParams{Text: "new", IsActive: true, TagIDs: ids}); err == nil {
		t.Fatal("expected tag insert failure on create")
	}
	active, text := true, "updated"
	if _, err := st.UpdateSituation(ctx, draft.ID, UpdateSituationParams{Text: &text, IsActive: &active, TagIDs: ids}); err == nil {
		t.Fatal("expected tag insert failure on update")
	}
	items, total, err := st.ListSituations(ctx, ListSituationsOpts{})
	if err != nil || total != 1 || len(items) != 1 || items[0].IsActive || items[0].Text != "draft" {
		t.Fatalf("only the original draft should remain: %+v, %v", items, err)
	}
}

func TestGetRandomSituationForMatchEnforcesExplicitTagSelection(t *testing.T) {
	db := openStoreIntegrationDB(t, "situation_explicit_tags_test")
	ctx := context.Background()

	const (
		matchID          = "10000000-0000-0000-0000-000000000001"
		safeTagID        = "20000000-0000-0000-0000-000000000001"
		nsfwTagID        = "20000000-0000-0000-0000-000000000002"
		secondExplicitID = "20000000-0000-0000-0000-000000000003"
		safeSituationID  = "30000000-0000-0000-0000-000000000001"
		mixedSituationID = "30000000-0000-0000-0000-000000000002"
		doubleExplicitID = "30000000-0000-0000-0000-000000000003"
	)

	if _, err := db.ExecContext(ctx, `
		INSERT INTO tags (id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection)
		VALUES
			($1, 'safe', 'Safe', 'situation', TRUE, TRUE, FALSE),
			($2, 'test-nsfw', 'NSFW', 'situation', TRUE, FALSE, TRUE),
			($3, 'private', 'Private', 'situation', TRUE, FALSE, TRUE)
	`, safeTagID, nsfwTagID, secondExplicitID); err != nil {
		t.Fatalf("seed situation tags: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO situations (id, text, is_active)
		VALUES
			($1, 'Safe situation', FALSE),
			($2, 'Safe and NSFW situation', FALSE),
			($3, 'Two explicit tags situation', FALSE)
	`, safeSituationID, mixedSituationID, doubleExplicitID); err != nil {
		t.Fatalf("seed situations: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO situation_tags (situation_id, tag_id)
		VALUES
			($4, $1),
			($5, $1),
			($5, $2),
			($6, $2),
			($6, $3)
	`, safeTagID, nsfwTagID, secondExplicitID, safeSituationID, mixedSituationID, doubleExplicitID); err != nil {
		t.Fatalf("seed situation tag selection: %v", err)
	}

	setOnlyActive := func(id string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `UPDATE situations SET is_active = (id = $1)`, id); err != nil {
			t.Fatalf("activate situation %s: %v", id, err)
		}
	}
	get := func(tagIDs []string, mode string) *Situation {
		t.Helper()
		situation, err := New(db).GetRandomSituationForMatch(ctx, matchID, tagIDs, mode)
		if err != nil {
			t.Fatalf("GetRandomSituationForMatch(%v, %s): %v", tagIDs, mode, err)
		}
		return situation
	}

	setOnlyActive(safeSituationID)
	if got := get([]string{safeTagID}, "only_selected"); got == nil || got.ID != safeSituationID {
		t.Fatalf("only_selected safe situation: got %+v", got)
	}

	setOnlyActive(mixedSituationID)
	if got := get([]string{safeTagID}, "only_selected"); got != nil {
		t.Fatalf("mixed situation with unselected NSFW tag: got %+v, want nil", got)
	}
	if got := get(nil, "any"); got != nil {
		t.Fatalf("any mode with unselected NSFW tag: got %+v, want nil", got)
	}
	if got := get([]string{nsfwTagID}, "any"); got == nil || got.ID != mixedSituationID {
		t.Fatalf("selected NSFW tag in any mode: got %+v", got)
	}

	setOnlyActive(doubleExplicitID)
	if got := get([]string{nsfwTagID}, "any"); got != nil {
		t.Fatalf("one of two explicit tags selected: got %+v, want nil", got)
	}
	if got := get([]string{nsfwTagID, secondExplicitID}, "any"); got == nil || got.ID != doubleExplicitID {
		t.Fatalf("both explicit tags selected: got %+v", got)
	}
}
