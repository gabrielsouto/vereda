package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
	_ "modernc.org/sqlite"
)

func TestCounterCachePorCodigo(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// A ordem dos IDs é diferente da ordem das chaves de ligação.
	setup := []string{
		"CREATE TABLE teams (id INTEGER PRIMARY KEY, code TEXT UNIQUE NOT NULL, total INTEGER, opened INTEGER)",
		"CREATE TABLE tickets (id INTEGER PRIMARY KEY, team_code TEXT, state TEXT)",
		"INSERT INTO teams VALUES (1,'1',42,42), (2,'001',42,42), (3,'ABC',42,42)",
		"INSERT INTO tickets VALUES (1,'001','open'), (2,'001','closed'), (3,'1','closed')",
	}
	for _, query := range setup {
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	cache := orm.CounterCache{
		Owners: "teams", Dependents: "tickets", ForeignKey: "team_code", BindingKey: "code", Column: "total",
		Counts: []orm.CounterField{{Column: "opened", Filter: orm.Eq(orm.Col("state"), orm.Value("open"))}},
	}
	read := func(q orm.Queryer) [][2]int {
		t.Helper()
		rows, err := q.QueryContext(ctx, "SELECT total, opened FROM teams ORDER BY code")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var result [][2]int
		for rows.Next() {
			var pair [2]int
			if err := rows.Scan(&pair[0], &pair[1]); err != nil {
				t.Fatal(err)
			}
			result = append(result, pair)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return result
	}
	var got [][][2]int
	for _, page := range []int{2, 0, 0} {
		if err := cache.Rebuild(ctx, db, orm.SQLite, 1, page); err != nil {
			t.Fatal(err)
		}
		got = append(got, read(db))
	}
	all := [][2]int{{2, 1}, {1, 0}, {0, 0}}
	want := [][][2]int{{{42, 42}, {1, 0}, {42, 42}}, all, all}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("contagens %v, esperava %v", got, want)
	}
	if php := os.Getenv("VEREDA_CAKE_PHP"); php != "" {
		fixture, err := filepath.Abs("../../reference/cake-standard/counter-binding-fixture.php")
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, php, fixture)
		cmd.Dir = os.Getenv("VEREDA_CAKE_APP")
		input, err := json.Marshal(setup)
		if err != nil {
			t.Fatal(err)
		}
		cmd.Stdin = bytes.NewReader(input)
		out, err := cmd.CombinedOutput()
		var cake [][][2]int
		if err != nil || json.Unmarshal(out, &cake) != nil || !reflect.DeepEqual(got, cake) {
			t.Fatalf("Go %v, Cake %s (%v)", got, out, err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := cache.LockStrings(ctx, tx, "001", "001"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE teams SET total=42"); err != nil {
		t.Fatal(err)
	}
	if err := cache.RefreshStrings(ctx, tx, "001", "001"); err != nil {
		t.Fatal(err)
	}
	if got := read(tx); !reflect.DeepEqual(got, [][2]int{{2, 1}, {42, 0}, {42, 0}}) {
		t.Fatal(got)
	}
	cache.BindingKey = "code invalid"
	if err := cache.Rebuild(ctx, tx, orm.SQLite, 1, 0); err == nil {
		t.Fatal("chave inválida aceita")
	}
}
