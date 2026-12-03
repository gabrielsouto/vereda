package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Translate lê e grava uma tabela de traduções indexada por (id, locale).
// A projeção descreve os campos traduzíveis. Use ponteiros quando NULL deve
// manter o valor da camada anterior e uma string vazia vale como tradução.
type Translate[T any] struct {
	DB         Queryer
	Root       string
	LockColumn string
	Default    string
	Fallback   string
	Overlay    func(*T, T)
	Projection[T]
}

// Load devolve traduções do registro. Uma lista de idiomas vazia lê todas.
func (t Translate[T]) Load(ctx context.Context, id int64, locales ...string) (map[string]T, error) {
	if err := t.validate(); err != nil {
		return nil, err
	}
	statement := "SELECT " + t.Name + ".locale, " + t.columnsSQL() + " FROM " + t.Name + " WHERE id = @id"
	args := []any{sql.Named("id", id)}
	if len(locales) > 0 {
		params := make([]string, 0, len(locales))
		for i, locale := range locales {
			name := fmt.Sprintf("lang%d", i)
			params = append(params, "@"+name)
			args = append(args, sql.Named(name, locale))
		}
		statement += " AND locale IN (" + strings.Join(params, ", ") + ")"
	}
	rows, err := t.DB.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := make(map[string]T)
	for rows.Next() {
		var locale string
		var value T
		if err := rows.Scan(append([]any{&locale}, t.Targets(&value)...)...); err != nil {
			return nil, err
		}
		found[locale] = value
	}
	return found, rows.Err()
}

// Resolve aplica primeiro o fallback e depois o idioma pedido sobre o original.
// Overlay deve atribuir os campos presentes ao valor recebido.
func (t Translate[T]) Resolve(original T, translations map[string]T, locale string) (T, error) {
	if t.Overlay == nil {
		return original, errors.New("orm: tradução exige função para aplicar os campos")
	}
	if locale == "" || locale == t.Default {
		return original, nil
	}
	if fallback, ok := translations[t.Fallback]; ok && locale != t.Fallback {
		t.Overlay(&original, fallback)
	}
	if selected, ok := translations[locale]; ok {
		t.Overlay(&original, selected)
	}
	return original, nil
}

// Save completa as traduções informadas numa transação. Cada idioma altera
// apenas as colunas da sua entrada. LockColumn é uma coluna atualizável da
// tabela principal usada para serializar as escritas do mesmo registro.
func (t Translate[T]) Save(ctx context.Context, id int64, changes map[string][]Column) error {
	if err := t.validate(); err != nil {
		return err
	}
	if !identifier.MatchString(t.Root) || !identifier.MatchString(t.LockColumn) {
		return errors.New("orm: tabela principal ou coluna de bloqueio da tradução inválida")
	}
	for locale, columns := range changes {
		if locale == "" || len(columns) == 0 {
			return errors.New("orm: cada tradução exige idioma e campos")
		}
		seen := make(map[string]bool, len(columns))
		for _, column := range columns {
			if !slices.Contains(t.Columns, column.Name) || seen[column.Name] {
				return fmt.Errorf("orm: coluna de tradução inválida ou duplicada %q", column.Name)
			}
			seen[column.Name] = true
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return transact(ctx, t.DB, true, func(db Queryer) error {
		_, err := db.ExecContext(ctx, "UPDATE "+t.Root+" SET "+t.LockColumn+" = "+t.LockColumn+" WHERE id = @id", sql.Named("id", id))
		if err != nil {
			return err
		}
		found, err := translationExists(ctx, db, "SELECT 1 FROM "+t.Root+" WHERE id = @id", sql.Named("id", id))
		if err != nil {
			return err
		}
		if !found {
			return sql.ErrNoRows
		}
		for _, locale := range slices.Sorted(maps.Keys(changes)) {
			if err := t.saveLocale(ctx, db, id, locale, changes[locale]); err != nil {
				return err
			}
		}
		return nil
	})
}

func (t Translate[T]) saveLocale(ctx context.Context, db Queryer, id int64, locale string, fields []Column) error {
	const where = " WHERE id = @id AND locale = @locale"
	keys := []any{sql.Named("id", id), sql.Named("locale", locale)}
	exists, err := translationExists(ctx, db, "SELECT 1 FROM "+t.Name+where, keys...)
	if err != nil {
		return err
	}
	if !exists {
		table := Table[T]{DB: db, Projection: t.Projection}
		return table.Insert(ctx, append([]Column{{Name: "id", Value: id}, {Name: "locale", Value: locale}}, fields...)...)
	}
	assignments := make([]string, 0, len(fields))
	for _, field := range fields {
		assignments = append(assignments, field.Name+" = @"+field.Name)
		keys = append(keys, sql.Named(field.Name, field.Value))
	}
	_, err = db.ExecContext(ctx, "UPDATE "+t.Name+" SET "+strings.Join(assignments, ", ")+where, keys...)
	return err
}

func translationExists(ctx context.Context, db Queryer, query string, args ...any) (bool, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	return rows.Next(), rows.Err()
}

func (t Translate[T]) validate() error {
	if t.DB == nil || !identifier.MatchString(t.Name) || t.Targets == nil || len(t.Columns) == 0 {
		return errors.New("orm: projeção ou conexão das traduções inválida")
	}
	for _, field := range t.Columns {
		if !identifier.MatchString(field) || strings.EqualFold(field, "id") || strings.EqualFold(field, "locale") {
			return fmt.Errorf("orm: coluna de tradução inválida %q", field)
		}
	}
	return nil
}
