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
