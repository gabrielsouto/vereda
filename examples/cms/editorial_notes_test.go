package main

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

func TestBehaviorsDasNotasEditoriais(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	notes := table.NewEditorialNotes(db, orm.SQLite)
	clock := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)
	notes.Timestamp.Now = func() time.Time { return clock }
	type counts struct{ total, open, priority int }
	check := func(id int64, want counts) {
		t.Helper()
		var got counts
		err := db.QueryRowContext(ctx, "SELECT editorial_total, editorial_open, editorial_priority FROM users WHERE id = ?", id).Scan(&got.total, &got.open, &got.priority)
		if err != nil || got != want {
			t.Fatalf("contadores de %d = %+v, esperava %+v, erro %v", id, got, want, err)
		}
	}
	note, err := notes.Create(ctx, entity.EditorialNote{UserID: 7, Subject: "Revisar índice", State: "open", Priority: true})
	if err != nil || !note.RecordedAt.Equal(clock) || !note.RevisedAt.Equal(clock) || note.ReviewedAt != nil {
		t.Fatalf("criação = %+v, %v", note, err)
	}
	check(7, counts{1, 1, 1})
	clock = clock.Add(time.Minute)
	touched, err := notes.Review(ctx, note.ID, 7)
	if err != nil || touched.ReviewedAt == nil || !touched.ReviewedAt.Equal(clock) || !touched.RevisedAt.Equal(note.RevisedAt) {
		t.Fatalf("touch = %+v, %v", touched, err)
	}
	check(7, counts{1, 1, 1})
	clock = clock.Add(time.Minute)
	touched.State, touched.Priority = "closed", false
	edited, err := notes.Edit(ctx, touched, 7)
	if err != nil || !edited.RevisedAt.Equal(clock) || !edited.RecordedAt.Equal(note.RecordedAt) ||
		edited.ReviewedAt == nil || !edited.ReviewedAt.Equal(*touched.ReviewedAt) {
		t.Fatalf("edição = %+v, %v", edited, err)
	}
	check(7, counts{1, 0, 0})
	clock = clock.Add(time.Minute)
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER bloquear_contador BEFORE UPDATE OF editorial_priority ON users
		WHEN NEW.id = 9 AND NEW.editorial_priority > 0 BEGIN SELECT RAISE(ABORT, 'falha no contador'); END`); err != nil {
		t.Fatal(err)
	}
	transfer := edited
	transfer.UserID, transfer.State, transfer.Priority = 9, "open", true
	if _, err := notes.Edit(ctx, transfer, 7); err == nil {
		t.Fatal("transferência deveria falhar no segundo dono")
	}
	got, err := notes.GetOwned(ctx, note.ID, 7)
	if err != nil || !reflect.DeepEqual(got, edited) {
		t.Fatalf("nota após rollback = %+v, esperava %+v, erro %v", got, edited, err)
	}
	check(7, counts{1, 0, 0})
	check(9, counts{})
	if _, err := db.ExecContext(ctx, "DROP TRIGGER bloquear_contador"); err != nil {
		t.Fatal(err)
	}
	moved, err := notes.Edit(ctx, transfer, 7)
	if err != nil || moved.UserID != 9 || !moved.RevisedAt.Equal(clock) {
		t.Fatalf("transferência = %+v, %v", moved, err)
	}
	check(7, counts{})
	check(9, counts{1, 1, 1})
	if err := notes.Remove(ctx, note.ID, 7); !errors.Is(err, table.ErrEditorialOwner) {
		t.Fatalf("exclusão pelo antigo dono = %v", err)
	}
	if err := notes.Remove(ctx, note.ID, 9); err != nil {
		t.Fatal(err)
	}
	check(9, counts{})
	if _, err := notes.GetOwned(ctx, note.ID, 9); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("nota excluída ainda disponível: %v", err)
	}
}
