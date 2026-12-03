package migrations

import (
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

// ShelvesV3 cria estantes e volumes com tipos, índices e chave estrangeira.
func ShelvesV3() []schema.Operation {
	return []schema.Operation{
		schema.CreateTable(schema.Table{
			Name: "shelves",
			Columns: []schema.Column{
				schema.ID(),
				{Name: "code", Type: schema.String, Length: 20},
				{Name: "title", Type: schema.String, Length: 150},
			},
			PrimaryKey: []string{"id"},
			Indexes:    []schema.Index{{Name: "shelves_code_unique", Columns: []string{"code"}, Unique: true}},
		}),
		schema.CreateTable(schema.Table{
			Name: "volumes",
			Columns: []schema.Column{
				schema.ID(),
				{Name: "shelf_id", Type: schema.Integer},
				{Name: "title", Type: schema.String, Length: 150},
				{Name: "price", Type: schema.Decimal, Precision: 10, Scale: 2, Null: true},
				{Name: "available", Type: schema.Boolean},
				{Name: "acquired_on", Type: schema.Date, Null: true},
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
		}),
	}
}

// ShelvesV4 cria o índice de preço e depois a coluna de resumo. O Down
// remove a coluna e depois o índice.
func ShelvesV4() []schema.Operation {
	return []schema.Operation{
		schema.AddIndex("volumes", schema.Index{Name: "volumes_price_idx", Columns: []string{"price"}}),
		schema.AddColumn("volumes", schema.Column{Name: "summary", Type: schema.Text, Null: true}),
	}
}

// All reúne as versões do CMS: notas (1 e 2) e estantes (3 e 4).
func All(dialect migrate.Dialect) ([]migrate.Migration, error) {
	versions := Notes(dialect)
	v3, err := schema.Migration(3, "criar estantes e volumes", dialect, ShelvesV3()...)
	if err != nil {
		return nil, err
	}
	v4, err := schema.Migration(4, "indexar preço e acrescentar resumo", dialect, ShelvesV4()...)
	if err != nil {
		return nil, err
	}
	return append(versions, v3, v4), nil
}
