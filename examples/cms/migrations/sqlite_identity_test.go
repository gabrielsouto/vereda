package migrations_test

import (
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

func TestSQLiteIdentityCatalog(t *testing.T) {
	db:=openSQLite(t)
	for _,tc:=range []struct{
		name,decl string
		identity,nullable bool
	}{
		{"rowid_alias","(id INTEGER PRIMARY KEY)",true,false},
		{"table_pk","(id INTEGER, PRIMARY KEY(id))",true,false},
		{"int_pk","(id INT PRIMARY KEY)",false,true},
		{"bigint_pk","(id BIGINT PRIMARY KEY)",false,true},
		{"descending_pk","(id INTEGER PRIMARY KEY DESC)",false,true},
		{"without_rowid","(id INTEGER PRIMARY KEY) WITHOUT ROWID",false,false},
		{"required_pk","(id INT NOT NULL PRIMARY KEY)",false,false},
		{"composite_pk","(id INTEGER, code INTEGER, PRIMARY KEY(id, code))",false,true},
	}{
		t.Run(tc.name,func(t *testing.T){
			if _,err:=db.ExecContext(t.Context(),"CREATE TABLE "+tc.name+" "+tc.decl);err!=nil {t.Fatal(err)}
			got,err:=schema.Inspect(t.Context(),db,migrate.SQLite,tc.name)
			if err!=nil {t.Fatal(err)}
			if c:=got.Columns[0];c.Identity!=tc.identity||c.Null!=tc.nullable {t.Fatalf("%+v; expected identity=%t nullable=%t",c,tc.identity,tc.nullable)}
			if tc.identity {
				res,err:=db.ExecContext(t.Context(),"INSERT INTO "+tc.name+" DEFAULT VALUES");if err!=nil {t.Fatal(err)}
				id,err:=res.LastInsertId();if err!=nil||id!=1 {t.Fatal(id,err)}
			}
		})
	}
}

func TestSQLiteGeneratedManualKey(t *testing.T) {
	db:=openSQLite(t)
	ctx:=t.Context()
	table:=schema.Table{Name:"manual_keys",Columns:[]schema.Column{{Name:"id",Type:schema.Integer},{Name:"label",Type:schema.Text}},PrimaryKey:[]string{"id"}}
	m,err:=schema.Migration(1,"manual keys",migrate.SQLite,schema.CreateTable(table))
	if err!=nil{t.Fatal(err)}
	runner:=migrate.Runner{DB:db,Dialect:migrate.SQLite,Migrations:[]migrate.Migration{m}}
	if err:=runner.Apply(ctx);err!=nil{t.Fatal(err)}
	if _,err:=db.ExecContext(ctx,"INSERT INTO manual_keys (label) VALUES ('no ID')");err==nil{t.Fatal("manual primary key was generated")}
	if _,err:=db.ExecContext(ctx,"INSERT INTO manual_keys (id,label) VALUES (10,'manual')");err!=nil{t.Fatal(err)}
	got,err:=schema.Inspect(ctx,db,migrate.SQLite,table.Name)
	if err!=nil||got.Columns[0]!=table.Columns[0]{t.Fatal(got,err)}
	ops,err:=schema.DiffForDialect(migrate.SQLite,[]schema.Table{got},[]schema.Table{table})
	if err!=nil||len(ops)!=0{t.Fatal(ops,err)}
	// A generated INTEGER rowid has signed 64-bit capacity, despite
	// the logical schema type being Integer for portability.
	auto:=schema.Table{Name:"auto_keys",Columns:[]schema.Column{schema.ID()},PrimaryKey:[]string{"id"}}
	v,err:=schema.Migration(2,"auto keys",migrate.SQLite,schema.CreateTable(auto))
	if err!=nil{t.Fatal(err)}
	runner.Migrations=append(runner.Migrations,v)
	if err:=runner.Apply(ctx);err!=nil{t.Fatal(err)}
	if _,err:=db.ExecContext(ctx,"INSERT INTO auto_keys VALUES (2147483648)");err!=nil{t.Fatal(err)}
	res,err:=db.ExecContext(ctx,"INSERT INTO auto_keys DEFAULT VALUES")
	if err!=nil{t.Fatal(err)}
	id,err:=res.LastInsertId()
	if err!=nil||id!=2147483649{t.Fatal(id,err)}
}
