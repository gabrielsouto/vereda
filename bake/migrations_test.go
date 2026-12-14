package bake

import(
 "context"
 "strings"
 "testing"
 "github.com/gabrielsouto/vereda/console"
 "github.com/gabrielsouto/vereda/migrate"
 "github.com/gabrielsouto/vereda/schema"
)

func TestMigrationGenerators(t *testing.T){
 root:=t.TempDir()
 writeFile(t,root,"go.mod","module example.com/fixture\n")
 writeFile(t,root,"migrations/migrations.go","package migrations\nfunc RegisterChecked(){}\n")
 table:=schema.Table{Name:"notes",Columns:[]schema.Column{schema.ID(),{Name:"title",Type:schema.String,Length:30}},PrimaryKey:[]string{"id"}}
 current:=[]schema.Table{table}
 dialect:=migrate.SQLite
 program:=console.New("fixture")
 if err:=Register(program,CLI{Snapshot:func(context.Context,*console.Invocation,[]string)(migrate.Dialect,[]schema.Table,error){return dialect,current,nil}});err!=nil{t.Fatal(err)}
 run:=func(args ...string)(int,string){return runBake(t,program,append(args,"--dir",root)...)}
 if code,out:=run("bake","migration","create_notes","--table","notes","--columns","title:string:30,price:decimal?:10:2","--version","1");code!=console.ExitOK{t.Fatal(code,out)}
 if code,out:=run("bake","migration","other","--table","other","--version","1");code!=console.ExitError{t.Fatal(code,out)}
 if code,out:=run("bake","seed","notes","--sql","INSERT INTO notes(title) VALUES ('test')");code!=console.ExitOK{t.Fatal(code,out)}
 if code,out:=run("bake","migration_snapshot","baseline","--version","2");code!=console.ExitOK{t.Fatal(code,out)}
 if code,out:=run("bake","migration_diff","same","--from","baseline","--version","3");code!=console.ExitError||!strings.Contains(out,"nenhuma alteração"){t.Fatal(code,out)}
 current=[]schema.Table{{Name:"notes",Columns:[]schema.Column{schema.ID()},PrimaryKey:[]string{"id"}}}
 if code,out:=run("bake","migration_diff","remove_title","--from","baseline","--version","3");code!=console.ExitError||!strings.Contains(out,"--allow-drop"){t.Fatal(code,out)}
 current=[]schema.Table{table}
 current[0].Columns=append(current[0].Columns,schema.Column{Name:"extra",Type:schema.Text,Null:true})
 if code,out:=run("bake","migration_diff","add_extra","--from","baseline","--version","3");code!=console.ExitOK{t.Fatal(code,out)}
 if got:=readFile(t,root,"migrations/m3_add_extra.go");!strings.Contains(got,"ADD COLUMN")||!strings.Contains(got,"DROP COLUMN"){t.Fatal(got)}
 dialect=migrate.MySQL
 if code,out:=run("bake","migration_diff","mismatch","--from","baseline","--version","4");code!=console.ExitError{t.Fatal(code,out)}
}
