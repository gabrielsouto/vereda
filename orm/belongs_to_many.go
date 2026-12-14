package orm

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// loader carrega uma associação depois da consulta principal.
type loader[T any] interface {
	load(ctx context.Context, db Queryer, items []T, source parentSelection, style identifierStyle) error
}

type parentSelection func(key string) (string, []any, error)

// BelongsToMany liga T a R por uma tabela de junção, como
// $this->belongsToMany('Tags') no Cake: articles ← articles_tags → tags.
//
// Contain carrega os destinos numa segunda consulta, com IN sobre os ids da
// primeira, como o Cake faz. ID lê a chave de T, e Set grava a lista carregada.
type BelongsToMany[T, R any] struct {
	Through          string        // tabela de junção: articles_tags
	ForeignKey       string        // coluna que aponta para T: article_id
	TargetForeignKey string        // coluna que aponta para R: tag_id
	Target           Projection[R] // tabela de destino e colunas lidas
	Sort             string        // coluna de ordenação no destino
	ID               func(*T) int64
	Set              func(*T, []R)
	style identifierStyle
}

func (b BelongsToMany[T, R]) containIn(q *Query[T]) { q.many = append(q.many, b) }

func (b BelongsToMany[T, R]) load(ctx context.Context, db Queryer, items []T, _ parentSelection, style identifierStyle) error {
	if style.enabled {b.style=style}

	if len(items) == 0 {
		return nil
	}
	if err:=b.validate();err!=nil{return err}
	ids:=make([]int64,0,len(items))
	seen:=map[int64]bool{}
	for i:=range items{
		id:=b.ID(&items[i])
		if !seen[id]{ids=append(ids,id);seen[id]=true}
	}
	byOwner:=map[int64][]R{}
	for offset:=0;offset<len(ids);offset+=999{
		batch:=ids[offset:min(offset+999,len(ids))]
		if err:=b.loadBatch(ctx,db,batch,byOwner);err!=nil{return err}
	}
	for i := range items {
		list := byOwner[b.ID(&items[i])]
		if list == nil {
			list = []R{} // carregado e vazio: "tags": [] no JSON
		}
		b.Set(&items[i], list)
	}
	return nil
}

func(b BelongsToMany[T,R]) validate()error{
 for _,name:=range []string{b.Through,b.ForeignKey,b.TargetForeignKey,b.Target.Name}{
  if !identifier.MatchString(name){return fmt.Errorf("orm: identificador de associação inválido %q",name)}
 }
 if b.Sort!=""&&!identifier.MatchString(b.Sort){return fmt.Errorf("orm: ordenação de associação inválida")}
 if err:=b.style.validate(b.Through,b.ForeignKey,b.TargetForeignKey,b.Target.Name);err!=nil{return err}
 return b.style.validate(b.Target.Columns...)
}

func(b BelongsToMany[T,R])loadBatch(ctx context.Context,db Queryer,ids []int64,byOwner map[int64][]R)error{
 params:=make([]string,len(ids));args:=make([]any,len(ids))
 for i,id:=range ids{
  name:=fmt.Sprintf("k%d",i);params[i]="@"+name;args[i]=sql.Named(name,id)
 }
 t,j:=b.Target.Name,b.Through
 s:=b.style
 statement:="SELECT "+s.qualified(j,b.ForeignKey)+", "+s.qualifiedColumns(t,b.Target.Columns)+
  " FROM "+s.name(t)+" INNER JOIN "+s.name(j)+" ON "+s.qualified(j,b.TargetForeignKey)+" = "+s.qualified(t,"id")+
  " WHERE "+s.qualified(j,b.ForeignKey)+" IN ("+strings.Join(params,", ")+")"
 if b.Sort!=""{statement+=" ORDER BY "+s.qualified(t,b.Sort)+" ASC"}
 rows,err:=db.QueryContext(ctx,statement,args...)
 if err!=nil{return err}
 defer rows.Close()
 for rows.Next(){
  var owner int64;var value R
  if err:=rows.Scan(append([]any{&owner},b.Target.Targets(&value)...)...);err!=nil{return err}
  byOwner[owner]=append(byOwner[owner],value)
 }
 return rows.Err()
}

// QuoteIdentifiers configures standalone link/unlink and matching SQL.
// Contain also inherits quoting from the source Table automatically.
func(b BelongsToMany[T,R]) QuoteIdentifiers(d Dialect) BelongsToMany[T,R] {
	b.style=identifierStyle{true,d}
	return b
}

// Matching filtra os registros ligados a algum destino cuja coluna tenha um dos
// valores, como $query->matching('Tags', ...) com Tags.title IN (...).
func (b BelongsToMany[T, R]) Matching(column string, values ...any) Condition {
	if len(values)==0{return Condition{SQL:"1 = 0"}}
	s:=b.style
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(values)), ", ")
	return Condition{
		SQL: "{this}."+s.name("id")+" IN (SELECT " + s.qualified(b.Through,b.ForeignKey) + " FROM " + s.name(b.Through) +
			" INNER JOIN " + s.name(b.Target.Name) + " ON " + s.qualified(b.Target.Name,"id") + " = " + s.qualified(b.Through,b.TargetForeignKey) +
			" WHERE " + s.qualified(b.Target.Name,column) + " IN (" + marks + "))",
		Args: values,
	}
}

// NotMatching filtra os registros sem nenhum destino, como $query->notMatching('Tags').
func (b BelongsToMany[T, R]) NotMatching() Condition {
	s:=b.style
	return Condition{SQL: "NOT EXISTS (SELECT 1 FROM " + s.name(b.Through) + " WHERE " + s.qualified(b.Through,b.ForeignKey) + " = {this}."+s.name("id")+")"}
}

// Link substitui as ligações de um registro pelos destinos indicados, como a
// estratégia 'replace' do save() do Cake: apaga as que saíram e insere as novas.
func (b BelongsToMany[T, R]) Link(ctx context.Context, db Queryer, id int64, targetIDs []int64) error {
	return b.changeLinks(ctx,db,id,targetIDs,true)
}

// AppendLinks inserts new junction rows without deleting existing links.
func(b BelongsToMany[T,R])AppendLinks(ctx context.Context,db Queryer,id int64,targetIDs []int64)error{
	return b.changeLinks(ctx,db,id,targetIDs,false)
}

func(b BelongsToMany[T,R])changeLinks(ctx context.Context,db Queryer,id int64,targetIDs []int64,replace bool)error{
	if err:=b.validate();err!=nil{return err}
	ids:=slices.Clone(targetIDs);slices.Sort(ids);ids=slices.Compact(ids)
	return linkTransaction(ctx,db,func(tx Queryer)error{return b.changeLinksTx(ctx,tx,id,ids,replace)})
}

func linkTransaction(ctx context.Context,db Queryer,fn func(Queryer)error)error{
	if inTransaction(db){return fn(db)}
	return transact(ctx,db,true,fn)
}

func(b BelongsToMany[T,R])changeLinksTx(ctx context.Context,db Queryer,id int64,targetIDs []int64,replace bool)error{
	rows, err := db.QueryContext(ctx, "SELECT "+b.style.name(b.TargetForeignKey)+" FROM "+b.style.name(b.Through)+" WHERE "+b.style.name(b.ForeignKey)+" = @owner",
		sql.Named("owner", id))
	if err != nil {
		return err
	}
	var current []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		current = append(current, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, v := range current {
		if replace && !slices.Contains(targetIDs, v) {
			if _, err := db.ExecContext(ctx, "DELETE FROM "+b.style.name(b.Through)+" WHERE "+b.style.name(b.ForeignKey)+" = @owner AND "+b.style.name(b.TargetForeignKey)+" = @target",
				sql.Named("owner", id), sql.Named("target", v)); err != nil {
				return err
			}
		}
	}
	for _, v := range targetIDs {
		if !slices.Contains(current, v) {
			if _, err := db.ExecContext(ctx, "INSERT INTO "+b.style.name(b.Through)+" ("+b.style.name(b.ForeignKey)+", "+b.style.name(b.TargetForeignKey)+") VALUES (@owner, @target)",
				sql.Named("owner", id), sql.Named("target", v)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Unlink removes only the specified junction rows, leaving both entities
// intact. An empty selection performs no writes.
func(b BelongsToMany[T,R])Unlink(ctx context.Context,db Queryer,id int64,targetIDs ...int64)error{
 if len(targetIDs)==0{return nil}
 if err:=b.validate();err!=nil{return err}
 return linkTransaction(ctx,db,func(tx Queryer)error{
  for _,target:=range orderedOwners(targetIDs){
   if _,err:=tx.ExecContext(ctx,"DELETE FROM "+b.style.name(b.Through)+" WHERE "+b.style.name(b.ForeignKey)+" = @owner AND "+b.style.name(b.TargetForeignKey)+" = @target",sql.Named("owner",id),sql.Named("target",target));err!=nil{return err}
  }
  return nil
 })
}

// TxQueryer é implementada por adaptadores de conexão, como Positional e
// LogQueries: a transação devolvida continua passando pelo adaptador. Um tx
// nil indica que a conexão não abre transações.
type TxQueryer interface {
	Queryer
	BeginQueryer(context.Context) (Queryer, *sql.Tx, error)
}

// txBeginner é implementada por *sql.DB.
type txBeginner interface {
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
}

// Transaction executa fn numa transação, como o save() atômico do Cake.
// Quando db não abre transações (por exemplo, já é uma *sql.Tx), fn usa db direto.
func Transaction(ctx context.Context, db Queryer, fn func(Queryer) error) error {
	return transact(ctx, db, false, fn)
}

func transact(ctx context.Context, db Queryer, requireCommit bool, fn func(Queryer) error) error {
	var q Queryer
	var tx *sql.Tx
	var err error
	switch d := db.(type) {
	case TxQueryer:
		q, tx, err = d.BeginQueryer(ctx)
	case txBeginner:
		tx, err = d.BeginTx(ctx, nil)
		q = tx
	default:
		q = db
	}
	if err != nil {
		return err
	}
	if tx == nil {
		if requireCommit {
			return ErrTransactionRequired
		}
		return fn(q)
	}
	defer tx.Rollback()
	if err := fn(q); err != nil {
		return err
	}
	return tx.Commit()
}
