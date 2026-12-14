package schema_test

import (
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

func TestTemporalPrecisionDDLAndDiff(t *testing.T) {
	for _,tc:=range []struct{
		d migrate.Dialect
		kind schema.Type
		precision schema.TemporalPrecision
		want string
	}{
		{migrate.PostgreSQL,schema.DateTime,3,"TIMESTAMP(3)"},
		{migrate.PostgreSQL,schema.DateTimeTZ,schema.WholeSeconds,"TIMESTAMP(0) WITH TIME ZONE"},
		{migrate.PostgreSQL,schema.DateTimeTZ,6,"TIMESTAMP WITH TIME ZONE"},
		{migrate.SQLServer,schema.DateTime,3,"DATETIME2(3)"},
		{migrate.SQLServer,schema.DateTimeTZ,4,"DATETIMEOFFSET(4)"},
		{migrate.SQLServer,schema.DateTimeTZ,schema.WholeSeconds,"DATETIMEOFFSET(0)"},
		{migrate.MySQL,schema.DateTime,6,"DATETIME(6)"},
		{migrate.SQLite,schema.DateTime,3,""},
		{migrate.PostgreSQL,schema.DateTime,7,""},
		{migrate.MySQL,schema.DateTime,7,""},
		{migrate.SQLServer,schema.Date,1,""},
		{migrate.SQLServer,schema.DateTime,-2,""},
	}{
		col:=schema.Column{Name:"moment",Type:tc.kind,TimePrecision:tc.precision,Null:true}
		table:=schema.Table{Name:"moments",Columns:[]schema.Column{schema.ID(),col},PrimaryKey:[]string{"id"}}
		m,err:=schema.Migration(1,"temporal",tc.d,schema.CreateTable(table))
		if tc.want==""{if err==nil{t.Fatalf("invalid temporal type accepted: %+v",tc)};continue}
		if err!=nil||!strings.Contains(m.Up[0],tc.want+" NULL"){t.Fatal(tc,m,err)}
	}
	for _,tc:=range []struct{d migrate.Dialect;kind schema.Type;explicit schema.TemporalPrecision}{
		{migrate.PostgreSQL,schema.DateTime,6},{migrate.PostgreSQL,schema.DateTimeTZ,6},
		{migrate.MySQL,schema.DateTime,schema.WholeSeconds},{migrate.SQLServer,schema.DateTime,schema.WholeSeconds},
		{migrate.SQLServer,schema.DateTimeTZ,7},
	}{
		before:=schema.Table{Name:"moments",Columns:[]schema.Column{{Name:"moment",Type:tc.kind}}}
		after:=schema.Table{Name:"moments",Columns:[]schema.Column{{Name:"moment",Type:tc.kind,TimePrecision:tc.explicit}}}
		ops,err:=schema.DiffForDialect(tc.d,[]schema.Table{before},[]schema.Table{after})
		if err!=nil||len(ops)!=0||after.Columns[0].TimePrecision!=tc.explicit{t.Fatal(tc,ops,err)}
	}
	before:=schema.Table{Name:"moments",Columns:[]schema.Column{{Name:"moment",Type:schema.DateTime}}}
	after:=schema.Table{Name:"moments",Columns:[]schema.Column{{Name:"moment",Type:schema.DateTime,TimePrecision:3}}}
	ops,err:=schema.DiffForDialect(migrate.PostgreSQL,[]schema.Table{before},[]schema.Table{after})
	if err!=nil||len(ops)!=1{t.Fatal(ops,err)}
	m,err:=schema.Migration(2,"change",migrate.PostgreSQL,ops...)
	if err!=nil||len(m.Up)!=1||len(m.Down)!=1||!strings.Contains(m.Up[0],"TYPE TIMESTAMP(3)")||!strings.HasSuffix(m.Down[0],"TYPE TIMESTAMP"){t.Fatal(m,err)}
}
