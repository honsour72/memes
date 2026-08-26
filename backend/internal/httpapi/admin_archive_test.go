package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"memes-backend/internal/store"
)

func TestDeleteMemeArchivesWithoutDeletingStoredImage(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sql mock: %v", err)
	}
	defer db.Close()

	const memeID = "45f02014-f98f-4dc8-ae60-4c4a06bb871e"
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE memes SET is_active = FALSE WHERE id = $1`)).
		WithArgs(memeID).
		WillReturnResult(sqlmock.NewResult(0, 1))

	files := &recordingStorage{}
	a := &Admin{Store: store.New(db), Storage: files}
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/memes/"+memeID, nil)
	w := httptest.NewRecorder()

	a.deleteMeme(w, req, memeID)

	if w.Code != http.StatusOK {
		t.Fatalf("delete meme: got HTTP %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if len(files.deletedURLs) != 0 {
		t.Fatalf("archiving deleted stored images: got %v", files.deletedURLs)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations: %v", err)
	}
}

func TestUpdateTagRestoresArchivedTag(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sql mock: %v", err)
	}
	defer db.Close()

	const tagID = "2b49f162-e136-4d2e-bb93-55ce0291b066"
	tagColumns := []string{
		"id", "slug", "label", "applies_to", "is_filterable", "is_safe_default",
		"requires_explicit_selection", "is_active", "created_at",
	}
	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, is_active, created_at
		FROM tags WHERE id = $1
	`)).WithArgs(tagID).WillReturnRows(sqlmock.NewRows(tagColumns).AddRow(
		tagID, "restorable", "Restorable", "both", true, false, false, false, time.Now(),
	))
	mock.ExpectQuery(regexp.QuoteMeta(`UPDATE tags SET is_active = $1 WHERE id = $2
		RETURNING id, slug, label, applies_to, is_filterable, is_safe_default, requires_explicit_selection, is_active, created_at`)).
		WithArgs(true, tagID).
		WillReturnRows(sqlmock.NewRows(tagColumns).AddRow(
			tagID, "restorable", "Restorable", "both", true, false, false, true, time.Now(),
		))

	a := &Admin{Store: store.New(db)}
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/tags/"+tagID, strings.NewReader(`{"isActive":true}`))
	w := httptest.NewRecorder()

	a.updateTag(w, req, tagID)

	if w.Code != http.StatusOK {
		t.Fatalf("restore tag: got HTTP %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if !regexp.MustCompile(`"isActive":true`).Match(w.Body.Bytes()) {
		t.Fatalf("restore tag response does not expose active state: %s", w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database expectations: %v", err)
	}
}

type recordingStorage struct {
	deletedURLs []string
}

func (s *recordingStorage) Save(context.Context, io.Reader, string) (string, error) {
	return "", nil
}

func (s *recordingStorage) Delete(_ context.Context, publicURL string) error {
	s.deletedURLs = append(s.deletedURLs, publicURL)
	return nil
}
