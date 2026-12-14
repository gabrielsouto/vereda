package orm

import (
	"context"
	"errors"

	"github.com/gabrielsouto/vereda/event"
)

// ErrTransactionRequired indica que o ORM não controla o commit da conexão.
var ErrTransactionRequired = errors.New("orm: a gravação exige uma conexão que abra transações")

// SavePlan descreve a gravação de um registro e das associações que dependem dele.
// As etapas antes do commit sempre recebem a conexão da mesma transação.
type SavePlan[T any] struct {
	Rules        func(context.Context, Queryer, *T) error
	Save         func(context.Context, Queryer, *T) error
	Associations []func(context.Context, Queryer, *T) error
	AfterSave    func(context.Context, Queryer, *T) error
	AfterCommit  func(context.Context, T)
	Events       *event.Bus[WriteEvent[T]]
}

// SaveGraph devolve o registro gravado depois do commit. A cópia de value é
// rasa. Se uma etapa precisar alterar slices ou ponteiros, crie a cópia primeiro.
// Depois de um rollback, nem o registro nem o evento AfterCommit são publicados.
func SaveGraph[T any](ctx context.Context, db Queryer, value T, plan SavePlan[T]) (T, error) {
	if plan.Save == nil {
		var zero T
		return zero, errors.New("orm: falta a etapa de gravação principal")
	}
	err := transact(ctx, db, true, func(tx Queryer) error {
		return saveInTransaction(ctx,tx,&value,plan)
	})
	if err != nil {
		var zero T
		return zero, err
	}
	if plan.AfterCommit != nil {
		plan.AfterCommit(ctx, value)
	}
	committed := value
	if err := plan.dispatch(ctx, AfterCommit, nil, &committed); err != nil {
		return value, &PostCommitError{Cause: err}
	}
	return value, nil
}

// saveInTransaction performs all pre-commit hooks and association writes.
func saveInTransaction[T any](ctx context.Context,tx Queryer,value *T,plan SavePlan[T])error{
	if plan.Rules != nil {
		if err := plan.dispatch(ctx, BeforeRules, tx, value); err != nil {
			return err
		}
		if err := plan.Rules(ctx, tx, value); err != nil {
			return err
		}
		if err := plan.dispatch(ctx, AfterRules, tx, value); err != nil {
			return err
		}
	}
	if err := plan.dispatch(ctx, BeforeSave, tx, value); err != nil {
		return err
	}
	if err := plan.Save(ctx, tx, value); err != nil {
		return err
	}
	for _, save := range plan.Associations {
		if err := save(ctx, tx, value); err != nil {
			return err
		}
	}
	if plan.AfterSave != nil {
		if err := plan.AfterSave(ctx, tx, value); err != nil {
			return err
		}
	}
	return plan.dispatch(ctx, AfterSave, tx, value)
}

// SaveMany saves all entities and their graphs in one transaction. A failed
// record rolls back the whole batch; no after-commit hooks run. As with
// SaveGraph, values are shallow copies. A post-commit error returns all
// committed entities and joins errors from the notification phase.
func SaveMany[T any](ctx context.Context,db Queryer,values []T,plan SavePlan[T])([]T,error){
 if len(values)==0{return []T{},nil}
 if plan.Save==nil{return nil,errors.New("orm: falta a etapa de gravação principal")}
 result:=append([]T(nil),values...)
 if err:=transact(ctx,db,true,func(tx Queryer)error{
  for i:=range result{
   if err:=saveInTransaction(ctx,tx,&result[i],plan);err!=nil{return err}
  }
  return nil
 });err!=nil{return nil,err}
 var post error
 for _,value:=range result{
  if plan.AfterCommit!=nil{plan.AfterCommit(ctx,value)}
  copy:=value
  if err:=plan.dispatch(ctx,AfterCommit,nil,&copy);err!=nil{post=errors.Join(post,err)}
 }
 if post!=nil{return result,&PostCommitError{Cause:post}}
 return result,nil
}

func(t Table[T])SaveMany(ctx context.Context,values []T,plan SavePlan[T])([]T,error){
 if t.Events!=nil{plan.Events=&t.Events.Writes}
 return SaveMany(ctx,t.DB,values,plan)
}

// DeleteManyByKey deletes a batch atomically. It uses raw key deletion,
// without entity callbacks or automatic application-level cascades.
// Database FK constraints remain in effect.
func(t Table[T])DeleteManyByKey(ctx context.Context,keys ...Key)(int64,error){
 if len(keys)==0{return 0,nil}
 for _,key:=range keys{if _,err:=t.keyColumns(key);err!=nil{return 0,err}}
 var total int64
 err:=transact(ctx,t.DB,true,func(tx Queryer)error{
  table:=t;table.DB=tx
  for _,key:=range keys{
   count,err:=table.DeleteByKey(ctx,key)
   if err!=nil{return err}
   total+=count
  }
  return nil
 })
 if err!=nil{return 0,err}
 return total,nil
}
