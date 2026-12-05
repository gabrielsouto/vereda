package bake

import (
	"fmt"
	"path"
	"strings"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

// projectSchemas gera os scripts opcionais de sessão e tradução do esqueleto.
// O projeto escolhe o dialeto e executa o script quando usar a tabela.
func projectSchemas() ([]File, error) {
	tables := []schema.Table{
		{
			Name:       "sessions",
			PrimaryKey: []string{"id"},
			Columns: []schema.Column{
				{Name: "id", Type: schema.String, Length: 40},
				{Name: "created", Type: schema.DateTime, Null: true},
				{Name: "modified", Type: schema.DateTime, Null: true},
				{Name: "data", Type: schema.Blob, Null: true},
				{Name: "expires", Type: schema.BigInteger, Null: true},
			},
		},
		{
			Name:       "i18n",
			PrimaryKey: []string{"id"},
			Columns: []schema.Column{
				schema.ID(),
				{Name: "locale", Type: schema.String, Length: 6},
				{Name: "model", Type: schema.String, Length: 255},
				{Name: "foreign_key", Type: schema.Integer},
				{Name: "field", Type: schema.String, Length: 255},
				{Name: "content", Type: schema.Text, Null: true},
			},
			Indexes: []schema.Index{
				{Name: "i18n_locale_field", Columns: []string{"locale", "model", "foreign_key", "field"}, Unique: true},
				{Name: "i18n_field", Columns: []string{"model", "foreign_key", "field"}},
			},
		},
	}
	var files []File
	for _, dialect := range []migrate.Dialect{migrate.SQLite, migrate.MySQL, migrate.SQLServer, migrate.PostgreSQL} {
		for _, table := range tables {
			m, err := schema.Migration(1, table.Name, dialect, schema.CreateTable(table))
			if err != nil {
				return nil, fmt.Errorf("bake: esquema inicial %s: %w", dialect, err)
			}
			files = append(files, File{
				Path:    path.Join("config/schema", string(dialect), table.Name+".sql"),
				Content: []byte(strings.Join(m.Up, ";\n") + ";\n"),
			})
		}
	}
	return files, nil
}
