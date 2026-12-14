package schema_test

import (
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

func TestNativeTypeDDL(t *testing.T) {
	for _, tc := range []struct {
		d migrate.Dialect
		kind schema.Type
		want string
	}{
		{migrate.MySQL,schema.JSON,"JSON"},
		{migrate.PostgreSQL,schema.JSON,"JSON"},
		{migrate.PostgreSQL,schema.JSONB,"JSONB"},
		{migrate.PostgreSQL,schema.UUID,"UUID"},
		{migrate.PostgreSQL,schema.DateTimeTZ,"TIMESTAMP WITH TIME ZONE"},
		{migrate.SQLServer,schema.UUID,"UNIQUEIDENTIFIER"},
		{migrate.SQLServer,schema.DateTimeTZ,"DATETIMEOFFSET(7)"},
		{migrate.SQLite,schema.JSON,""},
		{migrate.MySQL,schema.UUID,""},
		{migrate.SQLServer,schema.JSONB,""},
		{migrate.MySQL,schema.DateTimeTZ,""},
	} {
		t.Run(string(tc.d)+"/"+string(tc.kind),func(t *testing.T){
			col:=schema.Column{Name:"payload",Type:tc.kind,Null:true}
			m,err:=schema.Migration(1,"types",tc.d,schema.CreateTable(schema.Table{Name:"types",Columns:[]schema.Column{schema.ID(),col},PrimaryKey:[]string{"id"}}),schema.AddColumn("types",schema.Column{Name:"extra",Type:tc.kind,Null:true}))
			if tc.want=="" {
				if err==nil {t.Fatal("tipo indisponível aceito")}
				return
			}
			if err!=nil || !strings.Contains(m.Up[0],tc.want+" NULL") || !strings.Contains(m.Up[1],tc.want+" NULL") {t.Fatal(m,err)}
		})
	}
}

func TestSQLiteRejectsBigIntegerIdentity(t *testing.T) {
	table:=schema.Table{Name:"items",Columns:[]schema.Column{{Name:"id",Type:schema.BigInteger,Identity:true}},PrimaryKey:[]string{"id"}}
	if _,err:=schema.Migration(1,"identity",migrate.SQLite,schema.CreateTable(table));err==nil {t.Fatal("BIGINT PRIMARY KEY não gera rowid")}
	for _,d:=range []migrate.Dialect{migrate.SQLServer,migrate.MySQL,migrate.PostgreSQL}{
		if _,err:=schema.Migration(1,"identity",d,schema.CreateTable(table));err!=nil {t.Fatal(d,err)}
	}
}

func TestSQLiteExplicitIntegerKeyDDL(t *testing.T) {
	table:=schema.Table{Name:"items",Columns:[]schema.Column{{Name:"id",Type:schema.Integer}},PrimaryKey:[]string{"id"}}
	m,err:=schema.Migration(1,"manual",migrate.SQLite,schema.CreateTable(table))
	if err!=nil||!strings.Contains(m.Up[0],`"id" INT NOT NULL`){t.Fatal(m,err)}
}
