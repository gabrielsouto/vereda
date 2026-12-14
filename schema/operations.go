package schema

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gabrielsouto/vereda/migrate"
)

// Operation é uma mudança reversível de esquema.
type Operation interface {
	up(migrate.Dialect) ([]string, error)
	down(migrate.Dialect) ([]string, error)
}

type operation struct {
	validate func() error
	forward  func(migrate.Dialect) ([]string, error)
	reverse  func(migrate.Dialect) ([]string, error)
}

func (o operation) up(d migrate.Dialect) ([]string, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	return o.forward(d)
}

func (o operation) down(d migrate.Dialect) ([]string, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	return o.reverse(d)
}

func invert(o operation) operation {
	return operation{validate: o.validate, forward: o.reverse, reverse: o.forward}
}

// CreateTable cria a tabela com chave primária, chaves estrangeiras e
// índices. O inverso é DROP TABLE.
func CreateTable(t Table) Operation { return createTable(t) }

// DropTable remove uma tabela. A definição completa permite recriá-la no Down.
func DropTable(t Table) Operation { return invert(createTable(t)) }

func createTable(t Table) operation {
	return operation{
		validate: t.validate,
		forward: func(d migrate.Dialect) ([]string, error) {
			inline := d == migrate.SQLite && len(t.PrimaryKey) == 1 && slices.ContainsFunc(t.Columns, func(c Column) bool {
				return c.Identity && c.Name == t.PrimaryKey[0]
			})
			var parts []string
			for _, c := range t.Columns {
				if err := validateColumnDialect(d, c); err != nil {
					return nil, err
				}
				typ := columnType(d,c)
				// SQLite also aliases a table-level INTEGER PRIMARY KEY to
				// rowid. INT has the same affinity but requires an explicit ID.
				if d == migrate.SQLite && !c.Identity && c.Type == Integer && slices.Equal(t.PrimaryKey,[]string{c.Name}) {
					typ = "INT"
				}
				parts = append(parts, columnDefinition(d,c,inline && c.Name == t.PrimaryKey[0],typ))
			}
			if len(t.PrimaryKey) > 0 && !inline {
				parts = append(parts, "CONSTRAINT "+quote(d, "pk_"+t.Name)+" PRIMARY KEY ("+quoteAll(d, t.PrimaryKey)+")")
			}
			// No MySQL os índices ficam na própria tabela: assim as chaves
			// estrangeiras usam o índice declarado, sem criar um automático.
			if d == migrate.MySQL {
				for _, i := range t.Indexes {
					kind := "INDEX "
					if i.Unique {
						kind = "UNIQUE INDEX "
					}
					parts = append(parts, kind+quote(d, i.Name)+" ("+quoteAll(d, i.Columns)+")")
				}
			}
			for _, fk := range t.ForeignKeys {
				if err := validateForeignKeyDialect(d, fk); err != nil {
					return nil, err
				}
				parts = append(parts, foreignKeySQL(d, fk))
			}
			statements := []string{"CREATE TABLE " + quote(d, t.Name) + " (" + strings.Join(parts, ", ") + ")"}
			if d != migrate.MySQL {
				for _, i := range t.Indexes {
					statements = append(statements, createIndexSQL(d, t.Name, i))
				}
			}
			return statements, supported(d)
		},
		reverse: func(d migrate.Dialect) ([]string, error) {
			return []string{"DROP TABLE " + quote(d, t.Name)}, supported(d)
		},
	}
}

// AddColumn acrescenta uma coluna. No SQLite uma coluna nova precisa aceitar
// NULL, porque o banco não preenche as linhas existentes sem valor padrão.
func AddColumn(table string, c Column) Operation { return addColumn(table, c) }

// DropColumn remove uma coluna; a definição permite recriá-la no Down.
func DropColumn(table string, c Column) Operation { return invert(addColumn(table, c)) }

func addColumn(table string, c Column) operation {
	return operation{
		validate: func() error {
			if err := checkName("tabela", table); err != nil {
				return err
			}
			if c.Identity {
				return fmt.Errorf("schema: %s: Identity só em CreateTable", c.Name)
			}
			return c.validate()
		},
		forward: func(d migrate.Dialect) ([]string, error) {
			if err := validateColumnDialect(d, c); err != nil {
				return nil, err
			}
			if d == migrate.SQLite && !c.Null {
				return nil, fmt.Errorf("schema: SQLite não acrescenta a coluna NOT NULL %q sem valor padrão", c.Name)
			}
			add := " ADD "
			if d != migrate.SQLServer {
				add = " ADD COLUMN "
			}
			return []string{"ALTER TABLE " + quote(d, table) + add + columnSQL(d, c, false)}, supported(d)
		},
		reverse: func(d migrate.Dialect) ([]string, error) {
			return []string{"ALTER TABLE " + quote(d, table) + " DROP COLUMN " + quote(d, c.Name)}, supported(d)
		},
	}
}

// AddIndex cria um índice secundário.
func AddIndex(table string, i Index) Operation { return addIndex(table, i) }

// DropIndex remove um índice; a definição permite recriá-lo no Down.
func DropIndex(table string, i Index) Operation { return invert(addIndex(table, i)) }

func addIndex(table string, i Index) operation {
	return operation{
		validate: func() error {
			if err := checkName("tabela", table); err != nil {
				return err
			}
			return i.validate(table, nil)
		},
		forward: func(d migrate.Dialect) ([]string, error) {
			return []string{createIndexSQL(d, table, i)}, supported(d)
		},
		reverse: func(d migrate.Dialect) ([]string, error) {
			return []string{dropIndexSQL(d, table, i)}, supported(d)
		},
	}
}

// AddForeignKey liga colunas existentes a outra tabela. O SQLite só aceita
// chaves estrangeiras declaradas em CreateTable.
func AddForeignKey(table string, fk ForeignKey) Operation { return addForeignKey(table, fk) }

// DropForeignKey remove uma chave estrangeira.
func DropForeignKey(table string, fk ForeignKey) Operation { return invert(addForeignKey(table, fk)) }

func addForeignKey(table string, fk ForeignKey) operation {
	unsupported := func(d migrate.Dialect) error {
		if d == migrate.SQLite {
			return fmt.Errorf("schema: SQLite não altera chaves estrangeiras de %s; declare-as em CreateTable", table)
		}
		return supported(d)
	}
	return operation{
		validate: func() error {
			if err := checkName("tabela", table); err != nil {
				return err
			}
			return fk.validate(table, nil)
		},
		forward: func(d migrate.Dialect) ([]string, error) {
			if err := validateForeignKeyDialect(d, fk); err != nil {
				return nil, err
			}
			return []string{"ALTER TABLE " + quote(d, table) + " ADD " + foreignKeySQL(d, fk)}, unsupported(d)
		},
		reverse: func(d migrate.Dialect) ([]string, error) {
			drop := " DROP CONSTRAINT "
			if d == migrate.MySQL {
				drop = " DROP FOREIGN KEY "
			}
			return []string{"ALTER TABLE " + quote(d, table) + drop + quote(d, fk.Name)}, unsupported(d)
		},
	}
}

func validateColumnDialect(d migrate.Dialect, c Column) error {
	// Only INTEGER PRIMARY KEY aliases SQLite's signed 64-bit rowid.
	if d == migrate.SQLite && c.Identity && c.Type != Integer {
		return fmt.Errorf("schema: SQLite exige INTEGER na identidade de %s (rowid de 64 bits)", c.Name)
	}
	var unsupportedType bool
	switch c.Type {
	case DateTimeTZ, UUID:
		unsupportedType = d != migrate.PostgreSQL && d != migrate.SQLServer
	case JSON:
		unsupportedType = d != migrate.PostgreSQL && d != migrate.MySQL
	case JSONB:
		unsupportedType = d != migrate.PostgreSQL
	}
	if unsupportedType {
		return fmt.Errorf("schema: %s: tipo %q indisponível em %s", c.Name, c.Type, d)
	}
	return validateTemporalPrecision(d,c)
}

func validateForeignKeyDialect(d migrate.Dialect, fk ForeignKey) error {
	for _, action := range []Action{fk.OnDelete, fk.OnUpdate} {
		// SQL Server não oferece RESTRICT, e InnoDB não oferece SET DEFAULT.
		// RESTRICT e NO ACTION do MySQL são equivalentes; use NoAction
		// para preservar a representação normalizada pelo catálogo.
		if (action == Restrict && (d == migrate.SQLServer || d == migrate.MySQL)) ||
			(action == SetDefault && d == migrate.MySQL) {
			return fmt.Errorf("schema: %s: regra %q indisponível em %s", fk.Name, action, d)
		}
	}
	return nil
}

// Migration monta uma versão do runner: Up executa as operações na ordem e
// Down executa os inversos na ordem contrária.
func Migration(version int64, name string, d migrate.Dialect, operations ...Operation) (migrate.Migration, error) {
	m := migrate.Migration{Version: version, Name: name}
	if len(operations) == 0 {
		return m, fmt.Errorf("schema: versão %d sem operações", version)
	}
	for i, op := range operations {
		up, err := op.up(d)
		if err != nil {
			return m, fmt.Errorf("versão %d, operação %d: %w", version, i+1, err)
		}
		m.Up = append(m.Up, up...)
	}
	for i := len(operations) - 1; i >= 0; i-- {
		down, err := operations[i].down(d)
		if err != nil {
			return m, fmt.Errorf("versão %d, operação %d: %w", version, i+1, err)
		}
		m.Down = append(m.Down, down...)
	}
	return m, nil
}
