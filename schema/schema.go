// Package schema declara tabelas, colunas, índices e chaves estrangeiras e
// gera o DDL de cada dialeto, como o Table do plugin Migrations do CakePHP.
// As operações são reversíveis: Migration monta o Up na ordem declarada e o
// Down com os inversos em ordem contrária, como o change() do Cake.
package schema

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/gabrielsouto/vereda/migrate"
)

// Type é o tipo abstrato de uma coluna, convertido para cada banco.
type Type string

const (
	Integer    Type = "integer"
	BigInteger Type = "biginteger"
	String     Type = "string"  // Length obrigatório
	Text       Type = "text"    // texto longo
	Blob       Type = "blob"    // dados binários
	Boolean    Type = "boolean" //
	Decimal    Type = "decimal" // Precision e Scale obrigatórios
	Date       Type = "date"
	DateTime   Type = "datetime"
	DateTimeTZ Type = "datetimetz"
	UUID       Type = "uuid"
	JSON       Type = "json"
	JSONB      Type = "jsonb"
)

// TemporalPrecision specifies fractional second digits. Zero preserves the
// existing dialect-specific default. WholeSeconds explicitly requests zero
// fractional digits, including in PostgreSQL where the default is six.
type TemporalPrecision int

const (
	DefaultTemporalPrecision TemporalPrecision = 0
	WholeSeconds TemporalPrecision = -1
)

// Column descreve uma coluna. Identity gera a chave numérica do banco e exige
// que a coluna seja a chave primária inteira da tabela.
type Column struct {
	Name      string `json:"name"`
	Type      Type   `json:"type"`
	Length    int    `json:"length,omitempty"`
	Precision int    `json:"precision,omitempty"`
	Scale     int    `json:"scale,omitempty"`
	TimePrecision TemporalPrecision `json:"time_precision,omitempty"`
	Null      bool   `json:"null"`
	Identity  bool   `json:"identity,omitempty"`
}

// Index é um índice secundário, único ou não.
type Index struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
}

// Action é a regra de exclusão ou atualização de uma chave estrangeira.
type Action string

const (
	NoAction   Action = "NO ACTION"
	Cascade    Action = "CASCADE"
	SetNull    Action = "SET NULL"
	Restrict   Action = "RESTRICT"
	SetDefault Action = "SET DEFAULT"
)

// ForeignKey liga colunas desta tabela à chave de outra.
type ForeignKey struct {
	Name              string   `json:"name"`
	Columns           []string `json:"columns"`
	References        string   `json:"references"`
	ReferencedColumns []string `json:"referenced_columns"`
	OnDelete          Action   `json:"on_delete"`
	OnUpdate          Action   `json:"on_update,omitempty"`
}

// Table é a definição completa de uma tabela.
type Table struct {
	Name        string       `json:"name"`
	Columns     []Column     `json:"columns"`
	PrimaryKey  []string     `json:"primary_key"`
	Indexes     []Index      `json:"indexes"`
	ForeignKeys []ForeignKey `json:"foreign_keys"`
}

// ID é a chave primária inteira gerada pelo banco, o "id" padrão do Cake.
func ID() Column { return Column{Name: "id", Type: Integer, Identity: true} }

var identifier = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

func checkName(kind, name string) error {
	if !identifier.MatchString(name) || len(name) > 60 {
		return fmt.Errorf("schema: nome de %s inválido %q", kind, name)
	}
	return nil
}

func checkColumns(table string, names []string, known map[string]bool) error {
	if len(names) == 0 {
		return fmt.Errorf("schema: %s: lista de colunas vazia", table)
	}
	for _, name := range names {
		if err := checkName("coluna", name); err != nil {
			return err
		}
		if known != nil && !known[name] {
			return fmt.Errorf("schema: %s não tem a coluna %q", table, name)
		}
	}
	return nil
}

func (c Column) validate() error {
	if err := checkName("coluna", c.Name); err != nil {
		return err
	}
	switch c.Type {
	case String:
		if c.Length < 1 || c.Length > 4000 {
			return fmt.Errorf("schema: %s: string exige Length entre 1 e 4000", c.Name)
		}
	case Decimal:
		if c.Precision < 1 || c.Precision > 38 || c.Scale < 0 || c.Scale > c.Precision {
			return fmt.Errorf("schema: %s: decimal exige Precision 1..38 e Scale até Precision", c.Name)
		}
	case Integer, BigInteger, Text, Blob, Boolean, Date, DateTime, DateTimeTZ, UUID, JSON, JSONB:
	default:
		return fmt.Errorf("schema: %s: tipo desconhecido %q", c.Name, c.Type)
	}
	if c.TimePrecision!=DefaultTemporalPrecision &&
		((c.Type!=DateTime&&c.Type!=DateTimeTZ)||c.TimePrecision<WholeSeconds||c.TimePrecision>7){
		return fmt.Errorf("schema: %s: precisão temporal inválida",c.Name)
	}
	if c.Identity && (c.Null || (c.Type != Integer && c.Type != BigInteger)) {
		return fmt.Errorf("schema: %s: Identity exige coluna inteira e não nula", c.Name)
	}
	return nil
}

func (t Table) validate() error {
	if err := checkName("tabela", t.Name); err != nil {
		return err
	}
	if len(t.Columns) == 0 {
		return fmt.Errorf("schema: %s sem colunas", t.Name)
	}
	known := make(map[string]bool)
	for _, c := range t.Columns {
		if err := c.validate(); err != nil {
			return err
		}
		if known[c.Name] {
			return fmt.Errorf("schema: %s: coluna repetida %q", t.Name, c.Name)
		}
		known[c.Name] = true
		if c.Identity && !slices.Equal(t.PrimaryKey, []string{c.Name}) {
			return fmt.Errorf("schema: %s: a coluna Identity %q deve ser a chave primária", t.Name, c.Name)
		}
	}
	if len(t.PrimaryKey) > 0 {
		if err := checkColumns(t.Name, t.PrimaryKey, known); err != nil {
			return err
		}
	}
	names := make(map[string]bool)
	for _, i := range t.Indexes {
		if err := i.validate(t.Name, known); err != nil {
			return err
		}
		if names[i.Name] {
			return fmt.Errorf("schema: nome repetido %q", i.Name)
		}
		names[i.Name] = true
	}
	for _, fk := range t.ForeignKeys {
		if err := fk.validate(t.Name, known); err != nil {
			return err
		}
		if names[fk.Name] {
			return fmt.Errorf("schema: nome repetido %q", fk.Name)
		}
		names[fk.Name] = true
	}
	return nil
}

func (i Index) validate(table string, known map[string]bool) error {
	if err := checkName("índice", i.Name); err != nil {
		return err
	}
	return checkColumns(table, i.Columns, known)
}

func (fk ForeignKey) validate(table string, known map[string]bool) error {
	if err := checkName("chave estrangeira", fk.Name); err != nil {
		return err
	}
	if err := checkName("tabela", fk.References); err != nil {
		return err
	}
	if err := checkColumns(table, fk.Columns, known); err != nil {
		return err
	}
	if err := checkColumns(fk.References, fk.ReferencedColumns, nil); err != nil {
		return err
	}
	if len(fk.Columns) != len(fk.ReferencedColumns) {
		return fmt.Errorf("schema: %s: colunas e referências em quantidades diferentes", fk.Name)
	}
	switch fk.OnDelete {
	case "", NoAction, Cascade, SetNull, Restrict, SetDefault:
	default:
		return fmt.Errorf("schema: %s: regra de exclusão desconhecida %q", fk.Name, fk.OnDelete)
	}
	switch fk.OnUpdate {
	case "", NoAction, Cascade, SetNull, Restrict, SetDefault:
	default:
		return fmt.Errorf("schema: %s: regra de atualização desconhecida %q", fk.Name, fk.OnUpdate)
	}
	return nil
}

func quote(d migrate.Dialect, name string) string {
	switch d {
	case migrate.SQLServer:
		return "[" + name + "]"
	case migrate.MySQL:
		return "`" + name + "`"
	default:
		return `"` + name + `"`
	}
}

func quoteAll(d migrate.Dialect, names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = quote(d, n)
	}
	return strings.Join(quoted, ", ")
}

func columnType(d migrate.Dialect, c Column) string {
	switch c.Type {
	case Integer:
		if d == migrate.SQLite {
			return "INTEGER"
		}
		return "INT"
	case BigInteger:
		return "BIGINT"
	case String:
		if d == migrate.SQLServer {
			return fmt.Sprintf("NVARCHAR(%d)", c.Length)
		}
		return fmt.Sprintf("VARCHAR(%d)", c.Length)
	case Text:
		if d == migrate.SQLServer {
			return "NVARCHAR(MAX)"
		}
		return "TEXT"
	case Blob:
		if d == migrate.PostgreSQL {
			return "BYTEA"
		}
		if d == migrate.SQLServer {
			return "VARBINARY(MAX)"
		}
		return "BLOB"
	case Boolean:
		switch d {
		case migrate.SQLServer:
			return "BIT"
		case migrate.MySQL:
			return "TINYINT(1)"
		}
		return "BOOLEAN"
	case Decimal:
		return fmt.Sprintf("DECIMAL(%d,%d)", c.Precision, c.Scale)
	case Date:
		return "DATE"
	case DateTimeTZ:
		if d == migrate.SQLServer {
			return fmt.Sprintf("DATETIMEOFFSET(%d)",temporalDigits(d,c))
		}
		return timestampType(d,c)+" WITH TIME ZONE"
	case UUID:
		if d == migrate.SQLServer {
			return "UNIQUEIDENTIFIER"
		}
		return "UUID"
	case JSON, JSONB:
		return strings.ToUpper(string(c.Type))
	default: // DateTime
		if d == migrate.PostgreSQL {
			return timestampType(d,c)
		}
		if d == migrate.SQLServer {
			return fmt.Sprintf("DATETIME2(%d)",temporalDigits(d,c))
		}
		if d==migrate.MySQL && temporalDigits(d,c)!=0 {
			return fmt.Sprintf("DATETIME(%d)",temporalDigits(d,c))
		}
		return "DATETIME"
	}
}

// columnSQL monta a definição da coluna. inlineKey indica a chave primária
// inteira do SQLite, que precisa ficar na própria coluna para gerar o rowid.
func columnSQL(d migrate.Dialect, c Column, inlineKey bool) string {
	return columnDefinition(d,c,inlineKey,columnType(d,c))
}

func columnDefinition(d migrate.Dialect,c Column,inlineKey bool,typ string) string {
	sql := quote(d, c.Name) + " " + typ
	switch {
	case inlineKey:
		return sql + " PRIMARY KEY"
	case c.Identity && d == migrate.SQLServer:
		sql += " IDENTITY(1,1)"
	case c.Identity && d == migrate.PostgreSQL:
		sql += " GENERATED BY DEFAULT AS IDENTITY"
	}
	if c.Null {
		sql += " NULL"
	} else {
		sql += " NOT NULL"
	}
	if c.Identity && d == migrate.MySQL {
		sql += " AUTO_INCREMENT"
	}
	return sql
}

func foreignKeySQL(d migrate.Dialect, fk ForeignKey) string {
	action := fk.OnDelete
	if action == "" {
		action = NoAction
	}
	sql := "CONSTRAINT " + quote(d, fk.Name) + " FOREIGN KEY (" + quoteAll(d, fk.Columns) + ") REFERENCES " +
		quote(d, fk.References) + " (" + quoteAll(d, fk.ReferencedColumns) + ") ON DELETE " + string(action)
	if fk.OnUpdate != "" && fk.OnUpdate != NoAction {
		sql += " ON UPDATE " + string(fk.OnUpdate)
	}
	return sql
}

// updateAction normaliza o padrão do banco para preservar snapshots antigos.
func updateAction(action Action) Action {
	if action == NoAction {
		return ""
	}
	return action
}

func createIndexSQL(d migrate.Dialect, table string, i Index) string {
	unique := ""
	if i.Unique {
		unique = "UNIQUE "
	}
	return "CREATE " + unique + "INDEX " + quote(d, i.Name) + " ON " + quote(d, table) + " (" + quoteAll(d, i.Columns) + ")"
}

func dropIndexSQL(d migrate.Dialect, table string, i Index) string {
	if d == migrate.SQLite || d == migrate.PostgreSQL {
		return "DROP INDEX " + quote(d, i.Name)
	}
	return "DROP INDEX " + quote(d, i.Name) + " ON " + quote(d, table)
}

func supported(d migrate.Dialect) error {
	switch d {
	case migrate.SQLite, migrate.SQLServer, migrate.MySQL, migrate.PostgreSQL:
		return nil
	}
	return fmt.Errorf("schema: dialeto desconhecido %q", d)
}
