package migrations_test

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestQuotedTableCRUDAndAssociations(t *testing.T) {
	db:=openSQLite(t)
	ctx:=t.Context()
	for _,s:=range []string{
		`CREATE TABLE "Group" (id INTEGER PRIMARY KEY, "Select" TEXT NOT NULL)`,
		`CREATE TABLE "Order" (id INTEGER PRIMARY KEY, "From" INTEGER NOT NULL, "Select" TEXT NOT NULL, FOREIGN KEY ("From") REFERENCES "Group"(id))`,
		`CREATE TABLE "Where" (id INTEGER PRIMARY KEY, "From" INTEGER NOT NULL UNIQUE, "Select" TEXT NOT NULL)`,
		`CREATE TABLE "Limit" (id INTEGER PRIMARY KEY, "Select" TEXT NOT NULL)`,
		`CREATE TABLE "Join" ("Left" INTEGER NOT NULL, "Right" INTEGER NOT NULL, PRIMARY KEY ("Left","Right"))`,
		`INSERT INTO "Group" VALUES (1,'alpha'),(2,'beta'),(3,'gamma')`,
		`INSERT INTO "Where" VALUES (1,1,'profile')`,
		`INSERT INTO "Limit" VALUES (1,'first'),(2,'second')`,
	}{
		if _,err:=db.ExecContext(ctx,s);err!=nil{t.Fatal(err)}
	}
	type tag struct { ID int64; Label string }
	type child struct{ ID,Owner int64; Label string; Tags []tag }
	type profile struct{ ID,Owner int64; Label string }
	type root struct{ ID int64; Label string; Children []child; Profile *profile }
	target:=orm.Projection[tag]{Name:"Limit",Columns:[]string{"id","Select"},Targets:func(v *tag)[]any{return []any{&v.ID,&v.Label}}}
	tags:=orm.BelongsToMany[child,tag]{Through:"Join",ForeignKey:"Left",TargetForeignKey:"Right",Target:target,Sort:"Select",ID:func(v *child)int64{return v.ID},Set:func(v *child,values []tag){v.Tags=values}}
	cp:=orm.Projection[child]{Name:"Order",Columns:[]string{"id","From","Select"},Targets:func(v *child)[]any{return []any{&v.ID,&v.Owner,&v.Label}}}
	children:=(orm.Table[child]{DB:db,Projection:cp}).QuoteIdentifiers(orm.SQLite)
	rootTable:=(orm.Table[root]{DB:db,Projection:orm.Projection[root]{Name:"Group",Columns:[]string{"id","Select"},Targets:func(v *root)[]any{return []any{&v.ID,&v.Label}}}}).QuoteIdentifiers(orm.SQLite)
	id,err:=children.InsertID(ctx,orm.Column{Name:"From",Value:1},orm.Column{Name:"Select",Value:"new"})
	if err!=nil||id!=1{t.Fatal(id,err)}
	if n,err:=children.InsertMany(ctx,[]string{"From","Select"},[]any{1,"other"},[]any{2,"more"});err!=nil||n!=2{t.Fatal(n,err)}
	if err:=children.UpdateByID(ctx,id,orm.Column{Name:"Select",Value:"updated"});err!=nil{t.Fatal(err)}
	if n,err:=children.UpdateByKey(ctx,orm.Key{2},orm.Column{Name:"Select",Value:"second"});err!=nil||n!=1{t.Fatal(n,err)}
	if n,err:=children.UpdateAll(ctx,orm.Eq(orm.Col("id"),orm.Value(3)),orm.Column{Name:"Select",Value:"third"});err!=nil||n!=1{t.Fatal(n,err)}
	if ok,err:=children.ExistsBy(ctx,"Select","updated");err!=nil||!ok{t.Fatal(ok,err)}
	if row,err:=children.Find().OneByKey(ctx,orm.Key{id});err!=nil||row.Label!="updated"{t.Fatal(row,err)}
	if row,err:=children.Find().OneBy(ctx,"Select","second");err!=nil||row.ID!=2{t.Fatal(row,err)}
	if err:=tags.QuoteIdentifiers(orm.SQLite).Link(ctx,db,id,[]int64{1});err!=nil{t.Fatal(err)}
	if err:=tags.QuoteIdentifiers(orm.SQLite).AppendLinks(ctx,db,id,[]int64{2,2});err!=nil{t.Fatal(err)}
	if err:=tags.QuoteIdentifiers(orm.SQLite).Unlink(ctx,db,id,1);err!=nil{t.Fatal(err)}
	// Reading Contain inherits quoting even when the association itself
	// was declared without a dialect.
	many:=orm.HasMany[root,child]{Target:cp,ForeignKey:"From",ID:func(v *root)int64{return v.ID},OwnerID:func(v *child)int64{return v.Owner},Set:func(v *root,c []child){v.Children=c},Contains:[]orm.Association[child]{tags}}
	one:=orm.HasOne[root,profile]{Target:orm.Projection[profile]{Name:"Where",Columns:[]string{"id","From","Select"},Targets:func(v *profile)[]any{return []any{&v.ID,&v.Owner,&v.Label}}},ForeignKey:"From",ID:func(v *root)int64{return v.ID},OwnerID:func(v *profile)int64{return v.Owner},Set:func(v *root,p *profile){v.Profile=p}}
	for _,strategy:=range []orm.AssociationStrategy{orm.AssociationSelect,orm.AssociationSubquery}{
		many.Strategy=strategy
		q:=rootTable.Find().WherePredicate(orm.Gte(orm.Col("Group.id"),orm.Value(1))).
			Contain(many,one).OrderByID()
		page,err:=q.Paginate(ctx,orm.PageRequest{Page:1,Limit:1,Sort:"Select",Direction:"asc"})
		if err!=nil||page.Paging.TotalCount!=3||len(page.Items)!=1{t.Fatal(page,err)}
		v:=page.Items[0]
		if v.ID!=1||v.Profile==nil||v.Profile.Label!="profile"||len(v.Children)!=2||!reflect.DeepEqual(v.Children[0].Tags,[]tag{{2,"second"}})||v.Children[1].Label!="second"{t.Fatalf("strategy %v: %+v",strategy,v)}
	}
	type joined struct{ID,Owner int64; Label,OwnerLabel string; Root *root}
	joinedTable:=(orm.Table[joined]{DB:db,Projection:orm.Projection[joined]{Name:"Order",Columns:[]string{"id","From","Select"},Targets:func(v *joined)[]any{return []any{&v.ID,&v.Owner,&v.Label}}}}).QuoteIdentifiers(orm.SQLite)
	join:=orm.BelongsTo[joined]{ForeignKey:"From",Alias:"Left",Projection:orm.Projection[joined]{Name:"Group",Columns:[]string{"Select"},Targets:func(v *joined)[]any{return []any{&v.OwnerLabel}}}}
	optional:=orm.OptionalBelongsTo[joined,root]{Target:rootTable.Projection,ForeignID:func(v *joined)(int64,bool){return v.Owner,true},ID:func(v *root)int64{return v.ID},Set:func(v *joined,r *root){v.Root=r}}
	row,err:=joinedTable.Find().Contain(join,optional).WherePredicate(orm.Eq(orm.Col("Left.Select"),orm.Value("alpha"))).OneBy(ctx,"id",id)
	if err!=nil||row.OwnerLabel!="alpha"||row.Root==nil||row.Root.Label!="alpha"{t.Fatal(row,err)}
	options,err:=joinedTable.RelatedList(ctx,join,"Select")
	if err!=nil||len(options)!=3||options[0].Label!="alpha"{t.Fatal(options,err)}
	b:=tags.QuoteIdentifiers(orm.SQLite)
	matched,err:=children.Find().Where(b.Matching("Select","second")).All(ctx)
	if err!=nil||len(matched)!=1||matched[0].ID!=id{t.Fatal(matched,err)}
	unmatched,err:=children.Find().Where(b.NotMatching()).OrderByID().All(ctx)
	if err!=nil||len(unmatched)!=2{t.Fatal(unmatched,err)}
	if _,err:=children.Find().WherePredicate(orm.Eq(orm.Col("invalid;drop"),orm.Value(1))).All(ctx);err==nil{t.Fatal("invalid identifier accepted")}
	if err:=children.DeleteByID(ctx,2);err!=nil{t.Fatal(err)}
	if n,err:=children.DeleteByKey(ctx,orm.Key{3});err!=nil||n!=1{t.Fatal(n,err)}
	if _,err:=children.Find().OneBy(ctx,"id",2);!errors.Is(err,sql.ErrNoRows){t.Fatal(err)}
	// The opt-in mode must not change existing Table values.
	if _,err:=(orm.Table[child]{DB:db,Projection:cp}).Find().All(ctx);err==nil{t.Fatal("unquoted reserved identifiers unexpectedly accepted")}
}

func TestQuotedCompositeKeys(t *testing.T) {
	db:=openSQLite(t)
	ctx:=t.Context()
	if _,err:=db.ExecContext(ctx,`CREATE TABLE "Group" ("From" INTEGER NOT NULL, "To" INTEGER NOT NULL, "Select" TEXT NOT NULL, PRIMARY KEY("From","To"))`);err!=nil{t.Fatal(err)}
	type row struct{From,To int; Label string}
	table:=(orm.Table[row]{DB:db,KeyColumns:[]string{"From","To"},Projection:orm.Projection[row]{Name:"Group",Columns:[]string{"From","To","Select"},Targets:func(v *row)[]any{return []any{&v.From,&v.To,&v.Label}}}}).QuoteIdentifiers(orm.SQLite)
	if err:=table.Insert(ctx,orm.Column{Name:"From",Value:1},orm.Column{Name:"To",Value:2},orm.Column{Name:"Select",Value:"original"});err!=nil{t.Fatal(err)}
	if err:=orm.Transaction(ctx,db,func(tx orm.Queryer)error{
		copy:=table;copy.DB=tx
		if err:=copy.LockByKey(ctx,"Select",orm.Key{1,2});err!=nil{return err}
		_,err:=copy.UpdateByKey(ctx,orm.Key{1,2},orm.Column{Name:"Select",Value:"new"})
		return err
	});err!=nil{t.Fatal(err)}
	if v,err:=table.Find().OneByKey(ctx,orm.Key{1,2});err!=nil||v.Label!="new"{t.Fatal(v,err)}
	if n,err:=table.DeleteManyByKey(ctx,orm.Key{1,2});err!=nil||n!=1{t.Fatal(n,err)}
}
