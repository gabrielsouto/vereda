package orm

import (
	"fmt"
	"strings"
)

// QuoteIdentifiers opts into dialect-specific quoting for generated Table SQL.
// It returns a copy; raw Condition.SQL fragments remain trusted SQL supplied
// by the caller. Use WherePredicate for automatically quoted predicates.
func (t Table[T]) QuoteIdentifiers(d Dialect) Table[T] {
	t.Dialect=d
	t.quoted=true
	return t
}

type identifierStyle struct {
	enabled bool
	dialect Dialect
}

func (s identifierStyle) compiler() selectSQL {
	b:=selectSQL{}
	if s.enabled {
		b.quote=s.dialect.quoteIdentifier
		if b.quote==nil {b.fail("dialeto inválido para quoting de identificadores")}
	}
	return b
}

// name is only used for checked identifiers or literal framework identifiers.
// Invalid names never become unescaped SQL when quoting is enabled.
func (s identifierStyle) name(name string) string {
	if !s.enabled {return name}
	b:=s.compiler()
	return b.identifier(name,true)
}

func (s identifierStyle) columns(names []string) string {
	out:=make([]string,len(names))
	for i,name:=range names {out[i]=s.name(name)}
	return strings.Join(out,", ")
}

func (s identifierStyle) qualified(table,column string) string {
	return s.name(table)+"."+s.name(column)
}

func (s identifierStyle) validate(names ...string) error {
	if !s.enabled{return nil}
	b:=s.compiler()
	for _,name:=range names {b.identifier(name,false)}
	return b.err
}

func (t Table[T]) style() identifierStyle {
	return identifierStyle{enabled:t.quoted,dialect:t.Dialect}
}

func (t Table[T]) validateQuotedTable() error {
	if !t.quoted{return nil}
	if err:=t.style().validate(t.Name);err!=nil{return err}
	return t.style().validate(t.Columns...)
}

func (s identifierStyle) qualifiedColumns(table string, columns []string) string {
	parts:=make([]string,len(columns))
	for i,col:=range columns {parts[i]=s.qualified(table,col)}
	return strings.Join(parts,", ")
}

// WherePredicate adds an expression-builder predicate to a Table query.
// Parameters remain independent of earlier raw conditions and finders.
func (q Query[T]) WherePredicate(predicate Predicate) Query[T] {
	if q.err!=nil{return q}
	b:=q.table.style().compiler()
	b.args=append([]any(nil),q.args...)
	clause:=b.expr(predicate.Expr)
	if b.err!=nil {q.err=b.err;return q}
	q.where=append(append([]string(nil),q.where...),clause)
	q.args=b.args
	return q
}

func (q Query[T]) validateQuotedQuery() error {
	if q.err!=nil{return q.err}
	if err:=q.table.validateQuotedTable();err!=nil{return err}
	style:=q.table.style()
	for _,rel:=range q.related {
		if err:=style.validate(rel.Name,rel.qualifier(),rel.ForeignKey);err!=nil{return err}
		if err:=style.validate(rel.Columns...);err!=nil{return err}
	}
	if q.table.quoted && q.table.DB==nil {return fmt.Errorf("orm: Table sem conexão")}
	return nil
}
