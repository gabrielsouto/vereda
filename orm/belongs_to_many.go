package orm

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// loader carrega uma associação depois da consulta principal.
type loader[T any] interface {
	load(ctx context.Context, db Queryer, items []T, source parentSelection) error
}

type parentSelection func(key string) (string, []any, error)

// BelongsToMany liga T a R por uma tabela de junção, como
// $this->belongsToMany('Tags') no Cake: articles ← articles_tags → tags.
//
// Contain carrega os destinos numa segunda consulta, com IN sobre os ids da
// primeira, como o Cake faz. ID lê a chave de T, e Set grava a lista carregada.
type BelongsToMany[T, R any] struct {
	Through          string        // tabela de junção: articles_tags
	ForeignKey       string        // coluna que aponta para T: article_id
	TargetForeignKey string        // coluna que aponta para R: tag_id
	Target           Projection[R] // tabela de destino e colunas lidas
	Sort             string        // coluna de ordenação no destino
	ID               func(*T) int64
	Set              func(*T, []R)
}

func (b BelongsToMany[T, R]) containIn(q *Query[T]) { q.many = append(q.many, b) }

func (b BelongsToMany[T, R]) load(ctx context.Context, db Queryer, items []T, _ parentSelection) error {
	if len(items) == 0 {
		return nil
	}
	params := make([]string, len(items))
	args := make([]any, len(items))
	for i := range items {
		params[i] = fmt.Sprintf("@k%d", i)
		args[i] = sql.Named(fmt.Sprintf("k%d", i), b.ID(&items[i]))
	}
	t, j := b.Target.Name, b.Through
	statement := "SELECT " + j + "." + b.ForeignKey + ", " + b.Target.columnsSQL() +
		" FROM " + t + " INNER JOIN " + j + " ON " + j + "." + b.TargetForeignKey + " = " + t + ".id" +
		" WHERE " + j + "." + b.ForeignKey + " IN (" + strings.Join(params, ", ") + ")"
	if b.Sort != "" {
		statement += " ORDER BY " + t + "." + b.Sort + " ASC"
	}
	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	byOwner := map[int64][]R{}
	for rows.Next() {
		var owner int64
		var r R
		if err := rows.Scan(append([]any{&owner}, b.Target.Targets(&r)...)...); err != nil {
			return err
		}
		byOwner[owner] = append(byOwner[owner], r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range items {
		list := byOwner[b.ID(&items[i])]
		if list == nil {
			list = []R{} // carregado e vazio: "tags": [] no JSON
		}
		b.Set(&items[i], list)
	}
	return nil
}

// Matching filtra os registros ligados a algum destino cuja coluna tenha um dos
// valores, como $query->matching('Tags', ...) com Tags.title IN (...).
func (b BelongsToMany[T, R]) Matching(column string, values ...any) Condition {
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(values)), ", ")
	return Condition{
		SQL: "{this}.id IN (SELECT " + b.Through + "." + b.ForeignKey + " FROM " + b.Through +
			" INNER JOIN " + b.Target.Name + " ON " + b.Target.Name + ".id = " + b.Through + "." + b.TargetForeignKey +
			" WHERE " + b.Target.Name + "." + column + " IN (" + marks + "))",
		Args: values,
	}
}

// NotMatching filtra os registros sem nenhum destino, como $query->notMatching('Tags').
func (b BelongsToMany[T, R]) NotMatching() Condition {
	return Condition{SQL: "{this}.id NOT IN (SELECT " + b.Through + "." + b.ForeignKey + " FROM " + b.Through + ")"}
}

// Link substitui as ligações de um registro pelos destinos indicados, como a
// estratégia 'replace' do save() do Cake: apaga as que saíram e insere as novas.
func (b BelongsToMany[T, R]) Link(ctx context.Context, db Queryer, id int64, targetIDs []int64) error {
	rows, err := db.QueryContext(ctx, "SELECT "+b.TargetForeignKey+" FROM "+b.Through+" WHERE "+b.ForeignKey+" = @owner",
		sql.Named("owner", id))
	if err != nil {
		return err
	}
	var current []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		current = append(current, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, v := range current {
		if !slices.Contains(targetIDs, v) {
			if _, err := db.ExecContext(ctx, "DELETE FROM "+b.Through+" WHERE "+b.ForeignKey+" = @owner AND "+b.TargetForeignKey+" = @target",
				sql.Named("owner", id), sql.Named("target", v)); err != nil {
				return err
			}
		}
	}
	for _, v := range targetIDs {
		if !slices.Contains(current, v) {
			if _, err := db.ExecContext(ctx, "INSERT INTO "+b.Through+" ("+b.ForeignKey+", "+b.TargetForeignKey+") VALUES (@owner, @target)",
				sql.Named("owner", id), sql.Named("target", v)); err != nil {
				return err
			}
		}
	}
	return nil
}

// TxQueryer é implementada por adaptadores de conexão, como Positional e
// LogQueries: a transação devolvida continua passando pelo adaptador. Um tx
// nil indica que a conexão não abre transações.
type TxQueryer interface {
	Queryer
	BeginQueryer(context.Context) (Queryer, *sql.Tx, error)
}

// txBeginner é implementada por *sql.DB.
type txBeginner interface {
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
}

// Transaction executa fn numa transação, como o save() atômico do Cake.
// Quando db não abre transações (por exemplo, já é uma *sql.Tx), fn usa db direto.
func Transaction(ctx context.Context, db Queryer, fn func(Queryer) error) error {
	return transact(ctx, db, false, fn)
}

func transact(ctx context.Context, db Queryer, requireCommit bool, fn func(Queryer) error) error {
	var q Queryer
	var tx *sql.Tx
	var err error
	switch d := db.(type) {
	case TxQueryer:
		q, tx, err = d.BeginQueryer(ctx)
	case txBeginner:
		tx, err = d.BeginTx(ctx, nil)
		q = tx
	default:
		q = db
	}
	if err != nil {
		return err
	}
	if tx == nil {
		if requireCommit {
			return ErrTransactionRequired
		}
		return fn(q)
	}
	defer tx.Rollback()
	if err := fn(q); err != nil {
		return err
	}
	return tx.Commit()
}
