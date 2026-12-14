package schema

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/gabrielsouto/vereda/migrate"
)

// RebuildSQLiteTable recria uma tabela integralmente representada por Table,
// preservando o conjunto de colunas, a chave primária e a identidade.
// A sequência deve ser executada em uma transação (como faz migrate.Runner).
// Por segurança, recusa referências de entrada, triggers e índices avulsos.
// A conversão dos valores segue as regras de afinidade do SQLite.
func RebuildSQLiteTable(before, after Table) Operation {
	return operation{
		validate: func() error {
			if err := before.validate(); err != nil {
				return err
			}
			if err := after.validate(); err != nil {
				return err
			}
			if before.Name != after.Name || !slices.Equal(before.PrimaryKey, after.PrimaryKey) ||
				len(before.Columns) != len(after.Columns) {
				return fmt.Errorf("schema: recriação SQLite exige tabela, colunas e chave primária preservadas")
			}
			for i, c := range before.Columns {
				next := after.Columns[i]
				if c.Name != next.Name || c.Identity != next.Identity || (c.Identity && c != next) {
					return fmt.Errorf("schema: recriação SQLite não altera nome, ordem ou identidade de %s", c.Name)
				}
				// BIGINT PRIMARY KEY não é um alias de rowid no SQLite.
				if c.Identity && c.Type != Integer {
					return fmt.Errorf("schema: SQLite exige INTEGER na identidade de %s", c.Name)
				}
			}
			return nil
		},
		forward: func(d migrate.Dialect) ([]string, error) { return rebuildSQLite(d, before, after) },
		reverse: func(d migrate.Dialect) ([]string, error) { return rebuildSQLite(d, after, before) },
	}
}

func rebuildSQLite(d migrate.Dialect, before, after Table) ([]string, error) {
	if d != migrate.SQLite {
		return nil, fmt.Errorf("schema: recriação disponível somente no SQLite")
	}
	original, err := createTable(before).up(d)
	if err != nil {
		return nil, err
	}
	ddl, err := createTable(after).up(d)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(before.Name))
	tempName := fmt.Sprintf("_vereda_rebuild_%x", sum[:8])
	guardName := tempName + "_guard"
	table, temp := quote(d, before.Name), quote(d, tempName)
	guard := quote(d, guardName)
	// Os nomes usados nos literais passaram por checkName, que só aceita
	// letras minúsculas, números e sublinhados.
	literal := "'" + before.Name + "'"
	var knownIndexes []string
	for _, ix := range before.Indexes {
		knownIndexes = append(knownIndexes, "'"+ix.Name+"'")
	}
	unknownIndex := "origin <> 'pk'"
	if len(knownIndexes) > 0 {
		unknownIndex += " AND name NOT IN (" + strings.Join(knownIndexes, ", ") + ")"
	}
	var names, columnLiterals []string
	for _, c := range before.Columns {
		names = append(names, c.Name)
		columnLiterals = append(columnLiterals, "'"+c.Name+"'")
	}
	columnInfo := "pragma_table_xinfo(" + literal + ", 'main')"
	indexInfo := "pragma_index_list(" + literal + ", 'main')"
	// Recuse DDL que o modelo não representa (CHECK, COLLATE, AUTOINCREMENT,
	// índices de expressão etc.), mesmo quando os catálogos básicos coincidem.
	// A igualdade é deliberadamente conservadora: o DDL de origem deve
	// corresponder ao emitido por CreateTable.
	mismatch := "(SELECT COUNT(*) FROM main.sqlite_schema WHERE type = 'table' AND name = " +
		literal + " AND sql = " + sqliteLiteral(original[0]) + ") <> 1"
	for i, ix := range before.Indexes {
		mismatch += " OR (SELECT COUNT(*) FROM main.sqlite_schema WHERE type = 'index' AND name = " +
			sqliteLiteral(ix.Name) + " AND tbl_name = " + literal + " AND sql = " + sqliteLiteral(original[i+1]) + ") <> 1"
	}
	guardSQL := "INSERT INTO temp." + guard + " SELECT CASE WHEN " +
		mismatch + " OR " +
		"EXISTS (SELECT 1 FROM temp.sqlite_schema WHERE type IN ('table', 'view') AND lower(name) = " + literal + ") OR " +
		"EXISTS (SELECT 1 FROM main.sqlite_schema AS s JOIN pragma_foreign_key_list(s.name, 'main') AS f " +
		"WHERE s.type = 'table' AND lower(f.[table]) = " + literal + ") OR " +
		"EXISTS (SELECT 1 FROM main.sqlite_schema WHERE type = 'trigger' AND lower(tbl_name) = " + literal + ") OR " +
		"EXISTS (SELECT 1 FROM temp.sqlite_schema WHERE type = 'trigger' AND lower(tbl_name) = " + literal + ") OR " +
		"EXISTS (SELECT 1 FROM " + indexInfo + " WHERE (" + unknownIndex + ") OR partial <> 0 OR origin = 'u') OR " +
		"(SELECT COUNT(*) FROM " + indexInfo + " WHERE origin <> 'pk') <> " + fmt.Sprint(len(before.Indexes)) + " OR " +
		"EXISTS (SELECT 1 FROM " + columnInfo + " WHERE hidden <> 0 OR dflt_value IS NOT NULL OR name NOT IN (" + strings.Join(columnLiterals, ", ") + ")) OR " +
		"(SELECT COUNT(*) FROM " + columnInfo + ") <> " + fmt.Sprint(len(before.Columns)) + " OR " +
		"EXISTS (SELECT 1 FROM pragma_table_list(" + literal + ") WHERE [schema] = 'main' AND (type <> 'table' OR wr <> 0 OR strict <> 0)) " +
		"THEN NULL ELSE 1 END"
	columns := quoteAll(d, names)
	// Preserve o nome das constraints e só troque o nome no CREATE TABLE.
	create := strings.Replace(ddl[0], "CREATE TABLE "+table, "CREATE TABLE main."+temp, 1)
	statements := []string{
		"CREATE TEMP TABLE " + guard + " (vereda_rebuild_safe INTEGER NOT NULL)",
		guardSQL,
		create,
		"INSERT INTO main." + temp + " (" + columns + ") SELECT " + columns + " FROM main." + table,
		"DROP TABLE main." + table,
		"ALTER TABLE main." + temp + " RENAME TO " + table,
	}
	for _, stmt := range ddl[1:] {
		// Qualificar o índice força sua criação no schema main.
		stmt = strings.Replace(stmt, "INDEX ", "INDEX main.", 1)
		statements = append(statements, stmt)
	}
	// Verifique inclusive quando a conexão não aplica foreign_keys.
	statements = append(statements,
		"INSERT INTO temp."+guard+" SELECT CASE WHEN EXISTS (SELECT 1 FROM pragma_foreign_key_check("+literal+", 'main')) THEN NULL ELSE 1 END",
		"DROP TABLE temp."+guard,
	)
	return statements, nil
}

func sqliteLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
