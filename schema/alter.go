package schema

import (
	"fmt"

	"github.com/gabrielsouto/vereda/migrate"
)

// RenameTable muda o nome da tabela, preservando seus dados.
func RenameTable(from, to string) Operation {
	statement := func(d migrate.Dialect, oldName, newName string) []string {
		if d == migrate.SQLServer {
			return []string{"EXEC sp_rename N'" + oldName + "', N'" + newName + "', N'OBJECT'"}
		}
		return []string{"ALTER TABLE " + quote(d, oldName) + " RENAME TO " + quote(d, newName)}
	}
	return rename("tabela", from, to, statement)
}

// RenameColumn muda o nome de uma coluna existente, preservando seus dados.
func RenameColumn(table, from, to string) Operation {
	statement := func(d migrate.Dialect, oldName, newName string) []string {
		if d == migrate.SQLServer {
			return []string{"EXEC sp_rename N'" + table + "." + oldName + "', N'" + newName + "', N'COLUMN'"}
		}
		return []string{"ALTER TABLE " + quote(d, table) + " RENAME COLUMN " + quote(d, oldName) + " TO " + quote(d, newName)}
	}
	op := rename("coluna", from, to, statement)
	validate := op.validate
	op.validate = func() error {
		if err := checkName("tabela", table); err != nil {
			return err
		}
		return validate()
	}
	return op
}

func rename(kind, from, to string, statement func(migrate.Dialect, string, string) []string) operation {
	return operation{
		validate: func() error {
			if err := checkName(kind, from); err != nil {
				return err
			}
			if err := checkName(kind, to); err != nil {
				return err
			}
			if from == to {
				return fmt.Errorf("schema: o novo nome de %s deve ser diferente de %q", kind, from)
			}
			return nil
		},
		forward: func(d migrate.Dialect) ([]string, error) { return statement(d, from, to), supported(d) },
		reverse: func(d migrate.Dialect) ([]string, error) { return statement(d, to, from), supported(d) },
	}
}

// ChangeColumn modifica o tipo ou a nulabilidade. O valor anterior define
// a operação inversa, e o banco valida a conversão dos dados existentes.
func ChangeColumn(table string, before, after Column) Operation {
	return operation{
		validate: func() error {
			if err := checkName("tabela", table); err != nil {
				return err
			}
			if before.Name != after.Name || before.Identity || after.Identity || before == after {
				return fmt.Errorf("schema: ChangeColumn exige uma mudança em %s.%s com nome e identidade preservados", table, before.Name)
			}
			if err := before.validate(); err != nil {
				return err
			}
			return after.validate()
		},
		forward: func(d migrate.Dialect) ([]string, error) { return alterColumn(d, table, before, after) },
		reverse: func(d migrate.Dialect) ([]string, error) { return alterColumn(d, table, after, before) },
	}
}

func alterColumn(d migrate.Dialect, table string, from, to Column) ([]string, error) {
	if err := validateColumnDialect(d, to); err != nil {
		return nil, err
	}
	prefix := "ALTER TABLE " + quote(d, table)
	switch d {
	case migrate.MySQL:
		return []string{prefix + " MODIFY COLUMN " + columnSQL(d, to, false)}, nil
	case migrate.SQLServer:
		return []string{prefix + " ALTER COLUMN " + columnSQL(d, to, false)}, nil
	case migrate.PostgreSQL:
		prefix += " ALTER COLUMN " + quote(d, to.Name)
		var statements []string
		if columnType(d, from) != columnType(d, to) {
			statements = append(statements, prefix+" TYPE "+columnType(d, to))
		}
		if from.Null != to.Null {
			if to.Null {
				statements = append(statements, prefix+" DROP NOT NULL")
			} else {
				statements = append(statements, prefix+" SET NOT NULL")
			}
		}
		return statements, nil
	case migrate.SQLite:
		return nil, fmt.Errorf("schema: SQLite exige recriação de %s para alterar %s", table, to.Name)
	default:
		return nil, supported(d)
	}
}
