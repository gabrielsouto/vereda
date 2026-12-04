package schema_test

import (
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

// Os testes com banco ficam em examples/cms/migrations, onde há driver SQLite;
// o módulo do framework não depende de nenhum driver.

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
			{Name: "attachment", Type: schema.Blob, Null: true},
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

func TestDDLPorDialeto(t *testing.T) {
	for _, tc := range []struct {
		dialect migrate.Dialect
		want    []string
	}{
		{migrate.SQLServer, []string{
			"[id] INT IDENTITY(1,1) NOT NULL", "[title] NVARCHAR(150) NOT NULL", "[available] BIT NOT NULL",
			"[checked_at] DATETIME2(0) NULL", "[attachment] VARBINARY(MAX) NULL", "CONSTRAINT [pk_volumes] PRIMARY KEY ([id])",
			"CONSTRAINT [volumes_shelf_fk] FOREIGN KEY ([shelf_id]) REFERENCES [shelves] ([id]) ON DELETE CASCADE",
			"CREATE UNIQUE INDEX [volumes_shelf_title_unique] ON [volumes] ([shelf_id], [title])",
			"ALTER TABLE [volumes] ADD [summary] NVARCHAR(MAX) NULL", "DROP INDEX [volumes_price_idx] ON [volumes]",
		}},
		{migrate.MySQL, []string{
			"`id` INT NOT NULL AUTO_INCREMENT", "`available` TINYINT(1) NOT NULL", "`price` DECIMAL(10,2) NULL", "`attachment` BLOB NULL",
			"INDEX `volumes_shelf_idx` (`shelf_id`)", "UNIQUE INDEX `volumes_shelf_title_unique` (`shelf_id`, `title`)",
			"ALTER TABLE `volumes` ADD COLUMN `summary` TEXT NULL", "DROP INDEX `volumes_price_idx` ON `volumes`",
		}},
		{migrate.SQLite, []string{`"id" INTEGER PRIMARY KEY`, `"available" BOOLEAN NOT NULL`, `"attachment" BLOB NULL`, `DROP INDEX "volumes_price_idx"`}},
	} {
		m, err := schema.Migration(1, "teste", tc.dialect, schema.CreateTable(volumes()),
			schema.AddIndex("volumes", schema.Index{Name: "volumes_price_idx", Columns: []string{"price"}}),
			schema.AddColumn("volumes", schema.Column{Name: "summary", Type: schema.Text, Null: true}))
		if err != nil {
			t.Fatal(err)
		}
		all := strings.Join(append(m.Up, m.Down...), "\n")
		for _, w := range tc.want {
			if !strings.Contains(all, w) {
				t.Errorf("%s: faltou %q em\n%s", tc.dialect, w, all)
			}
		}
		if m.Down[0] != "ALTER TABLE "+map[migrate.Dialect]string{migrate.SQLServer: "[volumes]", migrate.MySQL: "`volumes`", migrate.SQLite: `"volumes"`}[tc.dialect]+" DROP COLUMN "+map[migrate.Dialect]string{migrate.SQLServer: "[summary]", migrate.MySQL: "`summary`", migrate.SQLite: `"summary"`}[tc.dialect] {
			t.Errorf("%s: o Down deveria começar pela última operação: %q", tc.dialect, m.Down[0])
		}
	}
}

func TestDeclaracoesInvalidas(t *testing.T) {
	bad := []schema.Operation{
		schema.CreateTable(schema.Table{Name: "Volumes", Columns: []schema.Column{schema.ID()}, PrimaryKey: []string{"id"}}),
		schema.CreateTable(schema.Table{Name: "volumes", Columns: []schema.Column{{Name: "title", Type: schema.String}}}),
		schema.CreateTable(schema.Table{Name: "volumes", Columns: []schema.Column{schema.ID()}}),
		schema.CreateTable(schema.Table{Name: "volumes", Columns: []schema.Column{{Name: "price", Type: schema.Decimal, Precision: 2, Scale: 3}}}),
		schema.CreateTable(schema.Table{Name: "volumes", Columns: []schema.Column{{Name: "a", Type: "uuid"}}}),
		schema.AddIndex("volumes", schema.Index{Name: "x"}),
		schema.AddColumn("volumes", schema.Column{Name: "summary", Type: schema.Text}),
		schema.AddForeignKey("volumes", volumes().ForeignKeys[0]),
	}
	for i, op := range bad {
		if _, err := schema.Migration(1, "teste", migrate.SQLite, op); err == nil {
			t.Errorf("operação %d deveria falhar", i)
		}
	}
	if _, err := schema.Migration(1, "teste", migrate.SQLServer, schema.AddForeignKey("volumes", volumes().ForeignKeys[0])); err != nil {
		t.Errorf("SQL Server aceita chave estrangeira em tabela existente: %v", err)
	}
	if _, err := schema.Migration(1, "vazia", migrate.SQLite); err == nil {
		t.Error("versão sem operações deveria falhar")
	}
}
