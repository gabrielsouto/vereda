package table

import (
	"context"
	"errors"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/orm"
)

const reviewNote orm.TimestampEvent = "Editorial.review"

var ErrEditorialOwner = errors.New("responsável pela nota diferente do usuário atual")

var editorialOpen = orm.Eq(orm.Col("state"), orm.Value("open"))

var editorialCounters = orm.CounterCache{
	Owners: "users", Dependents: "editorial_notes", ForeignKey: "user_id",
	Counts: []orm.CounterField{
		{Column: "editorial_total"},
		{Column: "editorial_open", Filter: editorialOpen},
		{Column: "editorial_priority", Filter: orm.And(editorialOpen, orm.Eq(orm.Col("priority"), orm.Value(true)))},
	},
}

type EditorialNotesTable struct {
	orm.Table[entity.EditorialNote]
}

// RebuildCounters recompõe as contagens editoriais da associação Users.
func (t EditorialNotesTable) RebuildCounters(ctx context.Context, limit, page int) error {
	return editorialCounters.Rebuild(ctx, t.DB, t.Dialect, limit, page)
}

func NewEditorialNotes(db orm.Queryer, dialect orm.Dialect) EditorialNotesTable {
	return EditorialNotesTable{orm.Table[entity.EditorialNote]{
		DB: db, Dialect: dialect,
		Timestamp: &orm.Timestamp{Events: map[orm.TimestampEvent][]string{
			orm.TimestampCreate: {"recorded_at", "revised_at"},
			orm.TimestampUpdate: {"revised_at"},
			reviewNote:          {"reviewed_at"},
		}},
		Projection: orm.Projection[entity.EditorialNote]{Name: "editorial_notes",
			Columns: []string{"id", "user_id", "subject", "state", "priority", "recorded_at", "revised_at", "reviewed_at"},
			Targets: func(note *entity.EditorialNote) []any {
				return []any{&note.ID, &note.UserID, &note.Subject, &note.State, &note.Priority, &note.RecordedAt, &note.RevisedAt, &note.ReviewedAt}
			},
		},
	}}
}

func (t EditorialNotesTable) GetOwned(ctx context.Context, id, actor int64) (entity.EditorialNote, error) {
	note, err := t.Find().OneByKey(ctx, orm.Key{id})
	if err == nil && note.UserID != actor {
		err = ErrEditorialOwner
	}
	return note, err
}

func (t EditorialNotesTable) Create(ctx context.Context, in entity.EditorialNote) (entity.EditorialNote, error) {
	return orm.SaveGraph(ctx, t.DB, in, orm.SavePlan[entity.EditorialNote]{
		Save: func(ctx context.Context, db orm.Queryer, note *entity.EditorialNote) error {
			if err := editorialCounters.Lock(ctx, db, note.UserID); err != nil {
				return err
			}
			t.DB = db
			id, err := t.InsertID(ctx, orm.Column{Name: "user_id", Value: note.UserID}, orm.Column{Name: "subject", Value: note.Subject},
				orm.Column{Name: "state", Value: note.State}, orm.Column{Name: "priority", Value: note.Priority})
			if err != nil {
				return err
			}
			*note, err = t.Find().OneByKey(ctx, orm.Key{id})
			return err
		},
		AfterSave: func(ctx context.Context, db orm.Queryer, note *entity.EditorialNote) error {
			return editorialCounters.Refresh(ctx, db, note.UserID)
		},
	})
}

func (t EditorialNotesTable) Edit(ctx context.Context, in entity.EditorialNote, actor int64) (entity.EditorialNote, error) {
	return t.changeOwned(ctx, in.ID, actor, func(ctx context.Context, tx EditorialNotesTable, note *entity.EditorialNote) error {
		if in.UserID == 0 {
			in.UserID = note.UserID
		}
		var columns []orm.Column
		if in.UserID != note.UserID {
			columns = append(columns, orm.Column{Name: "user_id", Value: in.UserID})
		}
		if in.Subject != note.Subject {
			columns = append(columns, orm.Column{Name: "subject", Value: in.Subject})
		}
		if in.State != note.State {
			columns = append(columns, orm.Column{Name: "state", Value: in.State})
		}
		if in.Priority != note.Priority {
			columns = append(columns, orm.Column{Name: "priority", Value: in.Priority})
		}
		if len(columns) == 0 {
			return nil
		}
		owners := []int64{note.UserID, in.UserID}
		if err := editorialCounters.Lock(ctx, tx.DB, owners...); err != nil {
			return err
		}
		if _, err := tx.UpdateByKey(ctx, orm.Key{in.ID}, columns...); err != nil {
			return err
		}
		if err := editorialCounters.Refresh(ctx, tx.DB, owners...); err != nil {
			return err
		}
		var err error
		*note, err = tx.Find().OneByKey(ctx, orm.Key{in.ID})
		return err
	})
}

func (t EditorialNotesTable) Review(ctx context.Context, id, actor int64) (entity.EditorialNote, error) {
	return t.changeOwned(ctx, id, actor, func(ctx context.Context, tx EditorialNotesTable, note *entity.EditorialNote) error {
		if _, err := tx.TouchByKey(ctx, orm.Key{id}, reviewNote); err != nil {
			return err
		}
		var err error
		*note, err = tx.Find().OneByKey(ctx, orm.Key{id})
		return err
	})
}

func (t EditorialNotesTable) Remove(ctx context.Context, id, actor int64) error {
	_, err := t.changeOwned(ctx, id, actor, func(ctx context.Context, tx EditorialNotesTable, note *entity.EditorialNote) error {
		if err := editorialCounters.Lock(ctx, tx.DB, note.UserID); err != nil {
			return err
		}
		if err := tx.DeleteByID(ctx, note.ID); err != nil {
			return err
		}
		return editorialCounters.Refresh(ctx, tx.DB, note.UserID)
	})
	return err
}

func (t EditorialNotesTable) changeOwned(ctx context.Context, id, actor int64,
	apply func(context.Context, EditorialNotesTable, *entity.EditorialNote) error,
) (entity.EditorialNote, error) {
	return orm.SaveGraph(ctx, t.DB, entity.EditorialNote{ID: id}, orm.SavePlan[entity.EditorialNote]{
		Save: func(ctx context.Context, db orm.Queryer, note *entity.EditorialNote) error {
			t.DB = db
			if err := t.LockByKey(ctx, "subject", orm.Key{id}); err != nil {
				return err
			}
			current, err := t.GetOwned(ctx, id, actor)
			if err != nil {
				return err
			}
			*note = current
			return apply(ctx, t, note)
		},
	})
}
