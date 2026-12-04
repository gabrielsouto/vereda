package migrations_test

import (
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/examples/cms/migrations"
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
	_ "modernc.org/sqlite"
)

func shelves() schema.Table {
	return schema.Table{
		Name: "shelves",
		Columns: []schema.Column{
			schema.ID(),
			{Name: "code", Type: schema.String, Length: 20},
		},
		PrimaryKey: []string{"id"},
		Indexes:    []schema.Index{{Name: "shelves_code_unique", Columns: []string{"code"}, Unique: true}},
	}
}

func volumes() schema.Table {
	return schema.Table{
		Name: "volumes",
		Columns: []schema.Column{
			schema.ID(),
			{Name: "shelf_id", Type: schema.Integer},
			{Name: "title", Type: schema.String, Length: 150},
			{Name: "price", Type: schema.Decimal, Precision: 10, Scale: 2, Null: true},
			{Name: "available", Type: schema.Boolean},
			{Name: "acquired_on", Type: schema.Date, Null: true},
			{Name: "checked_at", Type: schema.DateTime, Null: true},
			{Name: "copies", Type: schema.BigInteger},
		},
		PrimaryKey: []string{"id"},
		Indexes: []schema.Index{
			{Name: "volumes_shelf_idx", Columns: []string{"shelf_id"}},
			{Name: "volumes_shelf_title_unique", Columns: []string{"shelf_id", "title"}, Unique: true},
		},
		ForeignKeys: []schema.ForeignKey{{
			Name: "volumes_shelf_fk", Columns: []string{"shelf_id"},
			References: "shelves", ReferencedColumns: []string{"id"}, OnDelete: schema.Cascade,
		}},
	}
}

func openSQLite(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

func TestSchemaComDadosBinarios(t *testing.T) {
	ctx := t.Context()
	db := openSQLite(t)
	want := schema.Column{Name: "data", Type: schema.Blob, Null: true}
	version, err := schema.Migration(1, "armazenar sessões", migrate.SQLite, schema.CreateTable(schema.Table{
		Name: "sessions", PrimaryKey: []string{"id"}, Columns: []schema.Column{
			{Name: "id", Type: schema.String, Length: 40}, want,
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: []migrate.Migration{version}}
	if err := runner.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	data := []byte{0, 0x61, 0xff}
	if _, err := db.ExecContext(ctx, "INSERT INTO sessions (id, data) VALUES (?, ?)", "pauta", data); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := db.QueryRowContext(ctx, "SELECT data FROM sessions WHERE id = ?", "pauta").Scan(&stored); err != nil || !reflect.DeepEqual(stored, data) {
		t.Fatalf("dados binários: %x (%v)", stored, err)
	}
	table, err := schema.Inspect(ctx, db, migrate.SQLite, "sessions")
	if err != nil || len(table.Columns) != 2 || table.Columns[1] != want {
		t.Fatalf("schema inspecionado: %+v (%v)", table, err)
	}
}

func shelfVersions(t *testing.T) []migrate.Migration {
	t.Helper()
	v1, err := schema.Migration(1, "criar estantes e volumes", migrate.SQLite,
		schema.CreateTable(shelves()), schema.CreateTable(volumes()))
	if err != nil {
		t.Fatal(err)
	}
	v2, err := schema.Migration(2, "indexar preço e acrescentar resumo", migrate.SQLite,
		schema.AddIndex("volumes", schema.Index{Name: "volumes_price_idx", Columns: []string{"price"}}),
		schema.AddColumn("volumes", schema.Column{Name: "summary", Type: schema.Text, Null: true}))
	if err != nil {
		t.Fatal(err)
	}
	return []migrate.Migration{v1, v2}
}

func TestMigracaoDeclaraInspecionaERevertSQLite(t *testing.T) {
	ctx := t.Context()
	db := openSQLite(t)
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: shelfVersions(t)}
	if err := runner.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := schema.Inspect(ctx, db, migrate.SQLite, "volumes")
	if err != nil {
		t.Fatal(err)
	}
	want := volumes()
	want.Columns = append(want.Columns, schema.Column{Name: "summary", Type: schema.Text, Null: true})
	// Índices voltam ordenados por nome.
	want.Indexes = append([]schema.Index{{Name: "volumes_price_idx", Columns: []string{"price"}}}, want.Indexes...)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("esquema lido difere do declarado:\n%+v\n%+v", got, want)
	}

	if err := runner.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	got, err = schema.Inspect(ctx, db, migrate.SQLite, "volumes")
	if err != nil {
		t.Fatal(err)
	}
	if want := volumes(); !reflect.DeepEqual(got, want) {
		t.Fatalf("o Down não devolveu a versão 1:\n%+v\n%+v", got, want)
	}
	if err := runner.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := schema.Inspect(ctx, db, migrate.SQLite, "shelves"); !errors.Is(err, schema.ErrTableNotFound) {
		t.Fatalf("estantes deveriam ter sido removidas, recebi %v", err)
	}
}

// Uma falha no meio do Down desfaz a transação inteira: a versão continua
// aplicada e o esquema fica como estava, como no SQL Server.
func TestFalhaNoRollbackMantemHistoricoCoerente(t *testing.T) {
	ctx := t.Context()
	db := openSQLite(t)
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: shelfVersions(t)}
	if err := runner.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	before, err := schema.Inspect(ctx, db, migrate.SQLite, "volumes")
	if err != nil {
		t.Fatal(err)
	}
	// Sabota o segundo passo do Down: o índice some por fora do runner.
	if _, err := db.ExecContext(ctx, `DROP INDEX "volumes_price_idx"`); err != nil {
		t.Fatal(err)
	}
	if err := runner.Rollback(ctx); err == nil || !strings.Contains(err.Error(), "versão 2") {
		t.Fatalf("o rollback deveria falhar na versão 2, recebi %v", err)
	}
	state, err := runner.Status(ctx)
	if err != nil || !state[1].Applied || state[1].Dirty {
		t.Fatalf("a versão 2 deveria continuar aplicada: %+v (%v)", state, err)
	}
	after, err := schema.Inspect(ctx, db, migrate.SQLite, "volumes")
	if err != nil {
		t.Fatal(err)
	}
	before.Indexes = before.Indexes[1:]
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("a coluna removida no primeiro passo deveria ter voltado:\n%+v\n%+v", after, before)
	}
	if err := runner.Resolve(ctx, 2, false); err == nil {
		t.Fatal("Resolve só vale para versão interrompida")
	}
}

func TestResolveEncerraVersaoInterrompida(t *testing.T) {
	ctx := t.Context()
	db := openSQLite(t)
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: shelfVersions(t)}
	if err := runner.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	// Simula o que o MySQL deixa depois de uma falha: a versão marcada.
	if _, err := db.ExecContext(ctx, "UPDATE vereda_schema_versions SET dirty = 1 WHERE version_id = 2"); err != nil {
		t.Fatal(err)
	}
	if err := runner.Rollback(ctx); err == nil || !strings.Contains(err.Error(), "interrompida") {
		t.Fatalf("o runner deveria recusar versão interrompida, recebi %v", err)
	}
	if err := runner.Resolve(ctx, 9, true); err == nil {
		t.Fatal("versão não declarada deveria falhar")
	}
	if err := runner.Resolve(ctx, 2, true); err != nil {
		t.Fatal(err)
	}
	if err := runner.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO vereda_schema_versions (version_id, dirty) VALUES (2, 1)"); err != nil {
		t.Fatal(err)
	}
	if err := runner.Resolve(ctx, 2, false); err != nil {
		t.Fatal(err)
	}
	state, err := runner.Status(ctx)
	if err != nil || !state[0].Applied || state[1].Applied || state[1].Dirty {
		t.Fatalf("histórico inesperado %+v (%v)", state, err)
	}
}

func TestVersoesDoCMS(t *testing.T) {
	ctx := t.Context()
	db := openSQLite(t)
	for _, d := range []migrate.Dialect{migrate.SQLServer, migrate.MySQL} {
		if _, err := migrations.All(d); err != nil {
			t.Fatalf("%s: %v", d, err)
		}
	}
	all, err := migrations.All(migrate.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: all}
	if err := runner.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	volumes, err := schema.Inspect(ctx, db, migrate.SQLite, "volumes")
	if err != nil || len(volumes.Columns) != 7 || len(volumes.Indexes) != 3 || len(volumes.ForeignKeys) != 1 {
		t.Fatalf("volumes inesperado %+v (%v)", volumes, err)
	}
	for range 4 {
		if err := runner.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := schema.Inspect(ctx, db, migrate.SQLite, "notes"); !errors.Is(err, schema.ErrTableNotFound) {
		t.Fatalf("notas deveriam ter sido removidas, recebi %v", err)
	}
}
