// Package orm carrega entidades com suas associações, pagina e grava linhas, no estilo das Tables do CakePHP.
package orm

import (
	"context"
	"database/sql"
	"fmt"
	"iter"
	"regexp"
	"strings"

	"github.com/gabrielsouto/vereda/cache"
)

// Queryer é implementada por *sql.DB e *sql.Tx.
type Queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// Projection descreve colunas e os destinos de Scan, na mesma ordem.
// Nomes de tabela e coluna são identificadores definidos no código da aplicação.
type Projection[T any] struct {
	Name    string
	Columns []string
	Targets func(*T) []any
}

func (p Projection[T]) columnsSQL() string {
	return p.qualifiedColumns(p.Name)
}

func (p Projection[T]) qualifiedColumns(qualifier string) string {
	qualified := make([]string, len(p.Columns))
	for i, col := range p.Columns {
		qualified[i] = qualifier + "." + col
	}
	return strings.Join(qualified, ", ")
}

type Table[T any] struct {
	DB Queryer
	// Dialect define o SQL da paginação e da captura do ID gerado.
	Dialect Dialect
	quoted bool
	// Timestamp habilita o preenchimento de created e modified pela Table.
	Timestamp *Timestamp
	// KeyColumns declara a ordem das colunas da chave para os métodos por chave.
	// Quando omitida, a chave é id.
	KeyColumns []string
	Events     *TableEvents[T]
	// Finders are explicitly registered by the application, not reflection-based.
	Finders map[string]Finder[T]
	Projection[T]
}

// BelongsTo liga uma chave estrangeira obrigatória à coluna id da tabela de destino.
type BelongsTo[T any] struct {
	ForeignKey string
	// Alias distingue dois JOINs à mesma tabela quando a Table tem mais de uma relação com ela.
	Alias string
	Projection[T]
}

func (b BelongsTo[T]) qualifier() string {
	if b.Alias != "" {
		return b.Alias
	}
	return b.Name
}

type Query[T any] struct {
	table     Table[T]
	related   []BelongsTo[T]
	many      []loader[T]
	where     []string
	args      []any
	orderByID bool
	orderBy   string // ordenação escolhida em Paginate; substitui a ordem por id
	cache     *cache.Cache
	cacheKey  string
	err       error
}

func (t Table[T]) Find() Query[T] {
	return Query[T]{table: t}
}

// Finder aplica uma regra reutilizável a uma consulta sem acessar o banco.
// A aplicação pode capturar argumentos tipados quando declara o finder.
type Finder[T any] func(Query[T]) Query[T]

// With aplica finders na ordem indicada. A consulta continua aceitando Contain,
// ordenação e paginação antes de ser executada.
func (q Query[T]) With(finders ...Finder[T]) Query[T] {
	for _, find := range finders {
		q = find(q)
	}
	return q
}

// Association é uma associação que Contain sabe carregar: BelongsTo entra
// como JOIN na consulta principal; BelongsToMany, numa consulta extra com IN,
// como o contain() do Cake faz para cada tipo.
type Association[T any] interface {
	containIn(q *Query[T])
}

func (b BelongsTo[T]) containIn(q *Query[T]) {
	for i, existing := range q.related {
		if existing.qualifier() == b.qualifier() {
			q.related[i] = b
			return
		}
	}
	q.related = append(q.related, b)
}

// Contain seleciona as associações a carregar junto com a entidade.
func (q Query[T]) Contain(assocs ...Association[T]) Query[T] {
	q.related = append([]BelongsTo[T](nil), q.related...)
	q.many = append([]loader[T](nil), q.many...)
	for _, a := range assocs {
		a.containIn(&q)
	}
	return q
}

// Condition é um trecho de WHERE com parâmetros, criado por Matching e NotMatching.
// Os ? do SQL viram parâmetros nomeados e {this} vira o nome da tabela da consulta.
type Condition struct {
	SQL  string
	Args []any
}

// Where acrescenta uma condição à consulta, ligada às demais por AND.
func (q Query[T]) Where(c Condition) Query[T] {
	sqlText := strings.ReplaceAll(c.SQL, "{this}", q.table.style().name(q.table.Name))
	args := append([]any(nil), q.args...)
	for _, a := range c.Args {
		name := fmt.Sprintf("w%d", len(args))
		sqlText = strings.Replace(sqlText, "?", "@"+name, 1)
		args = append(args, sql.Named(name, a))
	}
	q.where = append(append([]string(nil), q.where...), sqlText)
	q.args = args
	return q
}

func (q Query[T]) OrderByID() Query[T] {
	q.orderByID = true
	return q
}

// from devolve a tabela principal com os JOINs escolhidos em Contain.
func (q Query[T]) from() string {
	t := q.table
	style:=t.style()
	from := style.name(t.Name)
	for _, r := range q.related {
		from += " INNER JOIN " + style.name(r.Name)
		if r.Alias != "" {
			from += " AS " + style.name(r.Alias)
		}
		from += " ON " + style.qualified(t.Name,r.ForeignKey) + " = " + style.qualified(r.qualifier(),"id")
	}
	return from
}

func (q Query[T]) statement(column string) string {
	t := q.table
	style:=t.style()
	columns := style.qualifiedColumns(t.Name,t.Columns)
	for _, r := range q.related {
		columns += ", " + style.qualifiedColumns(r.qualifier(),r.Columns)
	}
	statement := "SELECT " + columns + " FROM " + q.from() + q.whereSQL(column)
	return statement + q.orderSQL()
}

func (q Query[T]) orderSQL() string {
	switch {
	case q.orderBy != "":
		return " ORDER BY " + q.orderBy
	case q.orderByID:
		return " ORDER BY " + q.table.style().qualified(q.table.Name,"id") + " ASC"
	}
	return ""
}

// whereSQL junta as condições de Where e, em OneBy, a busca pela coluna.
func (q Query[T]) whereSQL(column string) string {
	conds := append([]string(nil), q.where...)
	if column != "" {
		conds = append(conds, q.table.style().qualified(q.table.Name,column)+" = @lookup")
	}
	if len(conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(conds, " AND ")
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// OneBy busca pela chave única indicada pela Table. O valor segue como parâmetro SQL.
// Uma busca sem resultado devolve sql.ErrNoRows.
func (q Query[T]) OneBy(ctx context.Context, column string, value any) (T, error) {
	var item T
	if !identifier.MatchString(column) {
		return item, fmt.Errorf("orm: coluna inválida %q", column)
	}
	q, err := q.beforeFind(ctx)
	if err != nil {
		return item, err
	}
	args := append(append([]any(nil), q.args...), sql.Named("lookup", value))
	items, err := q.list(ctx, q.statement(column), q.parentKeys(column, false, args), args...)
	if err != nil {
		return item, err
	}
	if len(items) == 0 {
		return item, sql.ErrNoRows
	}
	return items[0], nil
}

// Column é um par coluna/valor de uma linha a inserir.
type Column struct {
	Name  string
	Value any
}

// Insert grava uma linha na tabela. Cada valor segue como parâmetro nomeado com
// o nome da coluna: INSERT INTO articles (title) VALUES (@title).
// A chave primária fica a cargo do banco (IDENTITY no SQL Server, rowid no SQLite).
func (t Table[T]) Insert(ctx context.Context, columns ...Column) error {
	statement, args, err := t.insertStatement("", columns)
	if err != nil {
		return err
	}
	_, err = t.DB.ExecContext(ctx, statement, args...)
	return err
}

// InsertID insere uma linha e devolve a chave id gerada na mesma operação.
// SQL Server usa OUTPUT, PostgreSQL usa RETURNING, e SQLite e MySQL usam o resultado.
func (t Table[T]) InsertID(ctx context.Context, columns ...Column) (int64, error) {
	var output string
	if t.Dialect.outputIdentity {
		output = " OUTPUT INSERTED."+t.style().name("id")
	}
	statement, args, err := t.insertStatement(output, columns)
	if err != nil {
		return 0, err
	}
	if t.Dialect.returningIdentity {
		statement += " RETURNING "+t.style().name("id")
	}
	if !t.Dialect.outputIdentity && !t.Dialect.returningIdentity {
		result, err := t.DB.ExecContext(ctx, statement, args...)
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	}
	rows, err := t.DB.QueryContext(ctx, statement, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var id int64
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, err
		}
		return 0, sql.ErrNoRows
	}
	if err := rows.Scan(&id); err != nil {
		return 0, err
	}
	return id, rows.Close()
}

func (t Table[T]) insertStatement(output string, columns []Column) (string, []any, error) {
	if err:=t.validateQuotedTable();err!=nil{return "",nil,err}
	if t.quoted && t.DB==nil{return "",nil,fmt.Errorf("orm: Table sem conexão")}
	if t.Timestamp != nil {
		var err error
		columns, err = t.Timestamp.Apply(TimestampCreate, columns...)
		if err != nil {
			return "", nil, err
		}
	}
	names := make([]string, len(columns))
	params := make([]string, len(columns))
	args := make([]any, len(columns))
	for i, c := range columns {
		if !identifier.MatchString(c.Name) {
			return "", nil, fmt.Errorf("orm: coluna inválida %q", c.Name)
		}
		names[i] = t.style().name(c.Name)
		params[i] = "@" + c.Name
		args[i] = sql.Named(c.Name, c.Value)
	}
	statement := "INSERT INTO " + t.style().name(t.Name) + " (" + strings.Join(names, ", ") + ")" + output +
		" VALUES (" + strings.Join(params, ", ") + ")"
	return statement, args, nil
}

// UpdateByID grava as colunas indicadas na linha de id informado:
// UPDATE articles SET title = @title WHERE articles.id = @pk.
// Como o save() do Cake, só as colunas alteradas devem ser passadas; sem colunas, não há comando.
func (t Table[T]) UpdateByID(ctx context.Context, id any, columns ...Column) error {
	if err:=t.validateQuotedTable();err!=nil{return err}
	if len(columns) == 0 {
		return nil
	}
	if t.Timestamp != nil {
		var err error
		columns, err = t.Timestamp.Apply(TimestampUpdate, columns...)
		if err != nil {
			return err
		}
	}
	sets := make([]string, len(columns))
	args := make([]any, 0, len(columns)+1)
	for i, c := range columns {
		if !identifier.MatchString(c.Name) || c.Name == "pk" {
			return fmt.Errorf("orm: coluna inválida %q", c.Name)
		}
		sets[i] = t.style().name(c.Name) + " = @" + c.Name
		args = append(args, sql.Named(c.Name, c.Value))
	}
	args = append(args, sql.Named("pk", id))
	_, err := t.DB.ExecContext(ctx, "UPDATE "+t.style().name(t.Name)+" SET "+strings.Join(sets, ", ")+" WHERE "+t.style().qualified(t.Name,"id")+" = @pk", args...)
	return err
}

// DeleteByID apaga a linha de id informado, como o delete() do Cake.
// Devolve sql.ErrNoRows quando nenhuma linha foi apagada.
func (t Table[T]) DeleteByID(ctx context.Context, id any) error {
	if err:=t.validateQuotedTable();err!=nil{return err}
	res, err := t.DB.ExecContext(ctx, "DELETE FROM "+t.style().name(t.Name)+" WHERE "+t.style().qualified(t.Name,"id")+" = @pk", sql.Named("pk", id))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ExistsBy informa se alguma linha tem o valor na coluna, como o isUnique() do Cake precisa.
func (t Table[T]) ExistsBy(ctx context.Context, column string, value any) (bool, error) {
	return t.exists(ctx, t.Name, column, value)
}

// RelatedExists informa se a linha de destino da associação existe, como o existsIn() do Cake.
func (t Table[T]) RelatedExists(ctx context.Context, related BelongsTo[T], id any) (bool, error) {
	return t.exists(ctx, related.Name, "id", id)
}

// Option é um par valor/rótulo para um <select>, como cada item de find('list') no Cake.
type Option struct {
	Value string
	Label string
}

// RelatedList lista id e rótulo da tabela de destino da associação, ordenados
// pelo rótulo: o find('list', valueField: ...) do Cake.
func (t Table[T]) RelatedList(ctx context.Context, related BelongsTo[T], labelColumn string) ([]Option, error) {
	return listOptions(ctx, t.DB, related.Name, labelColumn, labelColumn,t.style())
}

// List lista id e rótulo de uma tabela na ordem da coluna indicada, como o
// find('list') do Cake. É o que preenche um <select> de associação.
func List(ctx context.Context, db Queryer, table, labelColumn, orderColumn string) ([]Option, error) {
	return listOptions(ctx,db,table,labelColumn,orderColumn,identifierStyle{})
}

// ListQuoted is List with dialect-aware identifier quoting.
func ListQuoted(ctx context.Context, db Queryer,d Dialect,table,labelColumn,orderColumn string)([]Option,error){
	return listOptions(ctx,db,table,labelColumn,orderColumn,identifierStyle{true,d})
}

func listOptions(ctx context.Context, db Queryer, table, labelColumn, orderColumn string,style identifierStyle) ([]Option, error) {
	if err:=style.validate(table,labelColumn,orderColumn);err!=nil{return nil,err}
	for _, name := range []string{table, labelColumn, orderColumn} {
		if !identifier.MatchString(name) {
			return nil, fmt.Errorf("orm: identificador inválido %q", name)
		}
	}
	rows, err := db.QueryContext(ctx, "SELECT "+style.qualified(table,"id")+", "+style.qualified(table,labelColumn)+" FROM "+style.name(table)+" ORDER BY "+style.qualified(table,orderColumn)+" ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	options := make([]Option, 0)
	for rows.Next() {
		var o Option
		var label sql.NullString
		if err := rows.Scan(&o.Value, &label); err != nil {
			return nil, err
		}
		o.Label = o.Value
		if label.Valid {
			o.Label = label.String
		}
		options = append(options, o)
	}
	return options, rows.Err()
}

func (t Table[T]) exists(ctx context.Context, table, column string, value any) (bool, error) {
	return t.existsExcept(ctx, table, column, value, nil)
}

func (t Table[T]) existsExcept(ctx context.Context, table, column string, value any, exceptID *int64) (bool, error) {
	if !identifier.MatchString(column) || !identifier.MatchString(table) {
		return false, fmt.Errorf("orm: tabela ou coluna inválida")
	}
	style:=t.style()
	if err:=style.validate(table,column);err!=nil{return false,err}
	statement := "SELECT 1 FROM " + style.name(table) + " WHERE " + style.qualified(table,column) + " = @lookup"
	args := []any{sql.Named("lookup", value)}
	if exceptID != nil {
		statement += " AND " + style.qualified(table,"id") + " <> @except"
		args = append(args, sql.Named("except", *exceptID))
	}
	rows, err := t.DB.QueryContext(ctx, statement, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	found := rows.Next()
	return found, rows.Err()
}

func (q Query[T]) scan(rows *sql.Rows, item *T) error {
	targets := q.table.Targets(item)
	for _, r := range q.related {
		targets = append(targets, r.Targets(item)...)
	}
	return rows.Scan(targets...)
}

// Cache faz All guardar o resultado em c sob key, como $query->cache($key,
// $config) no CakePHP. A chave identifica o resultado: consultas com filtros
// diferentes precisam de chaves diferentes. O beforeFind continua rodando a
// cada chamada; só a ida ao banco é evitada. Um Cache nil desativa o cache.
func (q Query[T]) Cache(c *cache.Cache, key string) Query[T] {
	q.cache, q.cacheKey = c, key
	return q
}

func (q Query[T]) All(ctx context.Context) ([]T, error) {
	q, err := q.beforeFind(ctx)
	if err != nil {
		return nil, err
	}
	load := func(ctx context.Context) ([]T, error) {
		return q.list(ctx, q.statement(""), q.parentKeys("", false, q.args), q.args...)
	}
	if q.cache != nil {
		return cache.Remember(ctx, q.cache, q.cacheKey, load)
	}
	return load(ctx)
}

// Iter executa a consulta a cada percurso e fecha o cursor ao encerrar o consumo.
// Associações carregadas em consultas separadas exigem a leitura do lote
// completo antes de entregar a primeira entidade.
func (q Query[T]) Iter(ctx context.Context) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		query, err := q.beforeFind(ctx)
		if err != nil {
			yield(zero, err)
			return
		}
		statement := query.statement("")
		if len(query.many) > 0 {
			items, err := query.list(ctx, statement, query.parentKeys("", false, query.args), query.args...)
			if err != nil {
				yield(zero, err)
				return
			}
			for _, item := range items {
				if !yield(item, nil) {
					return
				}
			}
			return
		}
		rows, err := query.table.DB.QueryContext(ctx, statement, query.args...)
		if err != nil {
			yield(zero, err)
			return
		}
		scanRows(rows, query.scan)(yield)
	}
}

// parentKeys recompõe o lado de origem somente quando uma associação usa
// subconsulta. A projeção é de uma coluna e a janela da página é preservada.
func (q Query[T]) parentKeys(lookup string, paginated bool, args []any) parentSelection {
	return func(key string) (string, []any, error) {
		if !identifier.MatchString(key) {
			return "", nil, fmt.Errorf("orm: coluna da origem inválida %q", key)
		}
		statement := "SELECT " + q.table.style().qualified(q.table.Name,key) + " FROM " + q.from() + q.whereSQL(lookup)
		if paginated {
			statement = q.table.Dialect.limit(statement + q.orderSQL())
			statement = "SELECT " + q.table.style().qualified("vereda_page",key) + " FROM (" + statement + ") AS " + q.table.style().name("vereda_page")
		}
		return rebind(statement, args)
	}
}

func (q Query[T]) list(ctx context.Context, statement string, source parentSelection, args ...any) ([]T, error) {
	rows, err := q.table.DB.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	items, err := scanList(rows, q.scan)
	if err != nil {
		return nil, err
	}
	for _, l := range q.many {
		if err := l.load(ctx, q.table.DB, items, source,q.table.style()); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func scanList[T any](rows *sql.Rows, scan func(*sql.Rows, *T) error) ([]T, error) {
	items := make([]T, 0)
	for item, err := range scanRows(rows, scan) {
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func scanRows[T any](rows *sql.Rows, scan func(*sql.Rows, *T) error) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		defer rows.Close()
		var zero T
		for rows.Next() {
			var item T
			if err := scan(rows, &item); err != nil {
				yield(zero, err)
				return
			}
			if !yield(item, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(zero, err)
		}
	}
}
