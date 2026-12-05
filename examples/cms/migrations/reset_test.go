package migrations_test

import (
	"database/sql"
	"slices"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	_ "modernc.org/sqlite"
)

func openResetDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+t.Name()+"?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

var authors = []migrate.Migration{
	{Version: 1, Name: "Authors", Up: []string{"CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL)"}, Down: []string{"DROP TABLE authors"}},
	{Version: 2, Name: "Books", Up: []string{"CREATE TABLE books (id INTEGER PRIMARY KEY, author_id INTEGER NOT NULL REFERENCES authors(id))"}, Down: []string{"DROP TABLE books"}},
}

// Como "migrations reset": remove todas as tabelas, inclusive as que não vêm
// das migrations e as ligadas por chave estrangeira, e reaplica tudo.
func TestResetRemoveTabelasEReaplica(t *testing.T) {
	db := openResetDB(t)
	ctx := t.Context()
	r := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: authors}
	if err := r.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"INSERT INTO authors (id, name) VALUES (1, 'Lia')",
		"INSERT INTO books (id, author_id) VALUES (1, 1)",
		"CREATE TABLE avulsa (id INTEGER)",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	preview, err := r.Reset(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"authors", "avulsa", "books", "vereda_schema_versions"}
	if !slices.Equal(preview, want) {
		t.Fatalf("dry-run: %v", preview)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM authors").Scan(&count); err != nil || count != 1 {
		t.Fatalf("dry-run alterou dados: %d %v", count, err)
	}
	if _, err := r.Reset(ctx, false); err != nil {
		t.Fatal(err)
	}
	tables, err := r.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tables, []string{"authors", "books", "vereda_schema_versions"}) {
		t.Fatalf("tabelas após reset: %v", tables)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM authors").Scan(&count); err != nil || count != 0 {
		t.Fatalf("dados após reset: %d %v", count, err)
	}
	status, err := r.Status(ctx)
	if err != nil || !status[0].Applied || !status[1].Applied {
		t.Fatalf("status após reset: %+v %v", status, err)
	}
	var fk int
	if err := db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("chaves estrangeiras não religadas: %d %v", fk, err)
	}
}

// Cada plugin tem seu histórico, como {plugin}_phinxlog no CakePHP.
func TestHistoricoSeparadoPorPlugin(t *testing.T) {
	db := openResetDB(t)
	ctx := t.Context()
	app := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: authors[:1]}
	blog := migrate.Runner{DB: db, Dialect: migrate.SQLite, Plugin: "BlogPosts", Migrations: []migrate.Migration{
		{Version: 1, Name: "Posts", Up: []string{"CREATE TABLE blog_posts (id INTEGER PRIMARY KEY)"}, Down: []string{"DROP TABLE blog_posts"}},
	}}
	if blog.Ledger() != "blog_posts_vereda_schema_versions" {
		t.Fatalf("histórico do plugin: %s", blog.Ledger())
	}
	if err := blog.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	status, err := app.Status(ctx)
	if err != nil || status[0].Applied {
		t.Fatalf("a versão 1 do plugin não pode marcar a da aplicação: %+v %v", status, err)
	}
	if err := app.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if err := blog.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	status, err = app.Status(ctx)
	if err != nil || !status[0].Applied {
		t.Fatalf("rollback do plugin afetou a aplicação: %+v %v", status, err)
	}
}
