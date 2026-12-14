package bake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

type snapshotFile struct {
	Dialect migrate.Dialect `json:"dialect"`
	// Selection vazia significa todas as tabelas da aplicação.
	Selection []string `json:"selection,omitempty"`
	Tables []schema.Table `json:"tables"`
}

type migrationData struct {
	Version int64
	Name, Kind string
	SQLDialect string
	Up, Down []string
	Table, Columns string
}

type seedData struct {
	Name, Type, SQL string
}

func quotedStrings(values []string) []string {
	result := make([]string,len(values))
	for i,v := range values { result[i]=strconv.Quote(v) }
	return result
}

func (cli CLI) migrationCommands() []console.Command {
	name:=[]console.Argument{{Name:"name",Required:true,Help:"Nome em snake_case"}}
	base:=[]console.Option{dirOption,forceOption,updateOption,themeOption}
	version:=console.Option{Name:"version",Help:"Versão inteira positiva (padrão: timestamp UTC)"}
	withVersion:=append(slices.Clone(base),version)
	commands:=[]console.Command{
		{Name:"bake migration",Summary:"Gera migration de criação de tabela com id e colunas.",Arguments:name,
			Options:append(slices.Clone(withVersion),console.Option{Name:"table",Help:"Tabela a criar"},console.Option{Name:"columns",Help:"Colunas name:type[:length|precision] separadas por vírgulas; ? indica NULL"},console.Option{Name:"dialect",Choices:[]string{"sqlite","mysql","sqlserver","postgres"},Help:"Gera migration específica do dialeto; sem opção, exige portabilidade nos quatro bancos"}),
			Run:func(_ context.Context,i *console.Invocation)error{return cli.generateMigration(i)}},
		{Name:"bake seed",Summary:"Gera seed com SQL fornecido explicitamente.",Arguments:name,
			Options:append(slices.Clone(base),console.Option{Name:"sql",Help:"Comando SQL de dados (não executado pelo Bake)"}),
			Run:func(_ context.Context,i *console.Invocation)error{return generateSeed(i)}},
	}
	if cli.Snapshot!=nil {
		for _,kind:=range []string{"migration_snapshot","migration_diff"} {
			options:=append(slices.Clone(withVersion),cli.AllOptions...)
			if kind=="migration_snapshot" {
				options=append(options,console.Option{Name:"tables",Help:"Tabelas separadas por vírgula; padrão: todas"})
			}else{
				options=append(options,console.Option{Name:"from",Help:"Nome do snapshot JSON de origem"},console.Option{Name:"allow-drop",Boolean:true,Help:"Permite gerar remoção de tabelas ou colunas"})
			}
			commands=append(commands,console.Command{Name:"bake "+kind,Summary:"Gera migration e snapshot a partir do catálogo.",Arguments:name,Options:options,
				Run:func(ctx context.Context,i *console.Invocation)error{return cli.generateSnapshot(ctx,i,kind)}})
		}
	}
	return commands
}

func generatorConfig(i *console.Invocation) (string,ProjectConfig,string,error) {
	root,name:=i.Option("dir"),i.Argument("name")
	cfg,err:=projectConfig(i,root)
	if err!=nil{return root,cfg,name,err}
	if cfg.Module=="" {return root,cfg,name,fmt.Errorf("bake: go.mod não encontrado em %s",root)}
	if len(name)>60 || !extensionName.MatchString(name) {return root,cfg,name,fmt.Errorf("bake: nome inválido %q; use snake_case",name)}
	return root,cfg,name,nil
}

func migrationVersion(root,name,raw string) (int64,error) {
	if raw=="" {raw=time.Now().UTC().Format("20060102150405")}
	v,err:=strconv.ParseInt(raw,10,64)
	if err!=nil||v<=0{return 0,fmt.Errorf("bake: versão de migration inválida %q",raw)}
	// Evita criar a mesma versão com dois nomes; a regeneração com o
	// mesmo nome continua submetida a --force/--update.
	prefix:=fmt.Sprintf("m%d_",v)
	entries,err:=os.ReadDir(filepath.Join(root,"migrations"))
	if err!=nil && !errors.Is(err,fs.ErrNotExist){return 0,err}
	for _,entry:=range entries {
		if strings.HasPrefix(entry.Name(),prefix)&&strings.HasSuffix(entry.Name(),".go")&&entry.Name()!=prefix+name+".go" {
			return 0,fmt.Errorf("bake: versão %d já existe; informe --version",v)
		}
	}
	return v,nil
}

func checkedRegistry(root string) error {
	source,err:=os.ReadFile(filepath.Join(root,"migrations","migrations.go"))
	if err!=nil{return err}
	if !strings.Contains(string(source),"func RegisterChecked(") {
		return fmt.Errorf("bake: atualize migrations/migrations.go para suportar RegisterChecked antes de gerar migrations")
	}
	return nil
}

// parseCreateColumns converte a declaração simples para tipos do schema.
// Os validadores de Migration conferem nomes, comprimentos e limites por dialeto.
func parseCreateColumns(raw string) ([]schema.Column,error) {
	columns:=[]schema.Column{schema.ID()}
	if strings.TrimSpace(raw)=="" {return columns,nil}
	for _,spec:=range strings.Split(raw,",") {
		fields:=strings.Split(strings.TrimSpace(spec),":")
		if len(fields)<2 || len(fields)>4 {return nil,fmt.Errorf("bake: coluna inválida %q",spec)}
		kind:=strings.TrimSuffix(fields[1],"?")
		c:=schema.Column{Name:fields[0],Type:schema.Type(kind),Null:strings.HasSuffix(fields[1],"?")}
		var err error
		switch c.Type {
		case schema.String:
			if len(fields)!=3{return nil,fmt.Errorf("bake: string exige comprimento em %q",spec)}
			c.Length,err=strconv.Atoi(fields[2])
		case schema.Decimal:
			if len(fields)!=4{return nil,fmt.Errorf("bake: decimal exige precisão e escala em %q",spec)}
			c.Precision,err=strconv.Atoi(fields[2])
			if err==nil {c.Scale,err=strconv.Atoi(fields[3])}
		case schema.DateTime,schema.DateTimeTZ:
			if len(fields)>3{return nil,fmt.Errorf("bake: precisão temporal inválida em %q",spec)}
			if len(fields)==3 {
				var digits int
				digits,err=strconv.Atoi(fields[2])
				if err==nil && (digits<0||digits>7){err=fmt.Errorf("precisão temporal deve ser 0..7")}
				if digits==0{c.TimePrecision=schema.WholeSeconds}else{c.TimePrecision=schema.TemporalPrecision(digits)}
			}
		default:
			if len(fields)!=2{return nil,fmt.Errorf("bake: tipo %q não recebe tamanho",kind)}
		}
		if err!=nil{return nil,fmt.Errorf("bake: coluna %q: %w",spec,err)}
		columns=append(columns,c)
	}
	return columns,nil
}

func (cli CLI) generateMigration(i *console.Invocation) error {
	root,cfg,name,err:=generatorConfig(i)
	if err!=nil{return err}
	if err=checkedRegistry(root);err!=nil{return err}
	version,err:=migrationVersion(root,name,i.Option("version"))
	if err!=nil{return err}
	columns,err:=parseCreateColumns(i.Option("columns"))
	if err!=nil{return err}
	table:=schema.Table{Name:i.Option("table"),Columns:columns,PrimaryKey:[]string{"id"}}
	// A portable migration remains the default. Nonportable types require
	// an explicit dialect and a matching runtime guard in the generated file.
	dialects:=[]migrate.Dialect{migrate.SQLite,migrate.MySQL,migrate.SQLServer,migrate.PostgreSQL}
	selected:=i.Option("dialect")
	if selected!=""{dialects=[]migrate.Dialect{migrate.Dialect(selected)}}
	for _,d:=range dialects{
		if _,err:=schema.Migration(version,Camelize(name),d,schema.CreateTable(table));err!=nil{return err}
	}
	sqlDialect:=""
	if selected!=""{sqlDialect=strconv.Quote(selected)}
	file,err:=cfg.TemplatesFor(root).file("migration/create.go.tmpl",fmt.Sprintf("migrations/m%d_%s.go",version,name),migrationData{
		Version:version,Name:Camelize(name),Table:strconv.Quote(table.Name),Columns:fmt.Sprintf("%#v",columns),SQLDialect:sqlDialect,
	})
	if err!=nil{return err}
	return write(i,root,cfg,[]File{file})
}

func generateSeed(i *console.Invocation) error {
	root,cfg,name,err:=generatorConfig(i)
	if err!=nil{return err}
	sql:=strings.TrimSpace(i.Option("sql"))
	if sql==""{return fmt.Errorf("bake: informe --sql com o comando do seed")}
	file,err:=cfg.TemplatesFor(root).file("migration/seed.go.tmpl","seeds/"+name+".go",seedData{Name:name,Type:Camelize(name)+"Seed",SQL:strconv.Quote(sql)})
	if err!=nil{return err}
	return write(i,root,cfg,[]File{file})
}

func removedObjects(before,after []schema.Table) bool {
	newTables:=map[string]schema.Table{}
	for _,table:=range after {newTables[table.Name]=table}
	for _,table:=range before {
		target,ok:=newTables[table.Name]
		if !ok {return true}
		for _,column:=range table.Columns {
			if !slices.ContainsFunc(target.Columns,func(c schema.Column)bool{return c.Name==column.Name}) {return true}
		}
	}
	return false
}

func (cli CLI) generateSnapshot(ctx context.Context,i *console.Invocation,kind string) error {
	root,cfg,name,err:=generatorConfig(i)
	if err!=nil{return err}
	if err=checkedRegistry(root);err!=nil{return err}
	version,err:=migrationVersion(root,name,i.Option("version"))
	if err!=nil{return err}
	var before snapshotFile
	var selection []string
	if kind=="migration_diff" {
		from:=i.Option("from")
		if !extensionName.MatchString(from)||from==name{return fmt.Errorf("bake: informe --from com outro snapshot existente")}
		data,err:=os.ReadFile(filepath.Join(root,"config","schema",from+".json"))
		if err!=nil{return err}
		if err=json.Unmarshal(data,&before);err!=nil{return err}
		if before.Dialect==""||before.Tables==nil{return fmt.Errorf("bake: snapshot inválido %q",from)}
		selection=slices.Clone(before.Selection)
	}else if raw:=i.Option("tables");raw!="" {
		for _,table:=range strings.Split(raw,",") {
			table=strings.TrimSpace(table)
			if !extensionName.MatchString(table){return fmt.Errorf("bake: tabela inválida %q",table)}
			selection=append(selection,table)
		}
		slices.Sort(selection)
		selection=slices.Compact(selection)
	}
	d,after,err:=cli.Snapshot(ctx,i,selection)
	if err!=nil{return err}
	if kind=="migration_diff"&&before.Dialect!=d{return fmt.Errorf("bake: snapshot é %s, conexão é %s",before.Dialect,d)}
	if kind=="migration_diff"&&!i.Bool("allow-drop")&&removedObjects(before.Tables,after){
		return fmt.Errorf("bake: diff remove tabelas ou colunas; revise e use --allow-drop")
	}
	ops,err:=schema.DiffForDialect(d,before.Tables,after)
	if err!=nil{return err}
	if len(ops)==0{return fmt.Errorf("bake: nenhuma alteração de schema")}
	m,err:=schema.Migration(version,Camelize(name),d,ops...)
	if err!=nil{return err}
	// SQL fixo conserva o plano revisado. A declaração recusa outro dialeto.
	file,err:=cfg.TemplatesFor(root).file("migration/sql.go.tmpl",fmt.Sprintf("migrations/m%d_%s.go",version,name),migrationData{
		Version:version,Name:m.Name,Kind:kind,SQLDialect:strconv.Quote(string(d)),Up:quotedStrings(m.Up),Down:quotedStrings(m.Down),
	})
	if err!=nil{return err}
	snapshot,err:=json.MarshalIndent(snapshotFile{Dialect:d,Selection:selection,Tables:after},"","  ")
	if err!=nil{return err}
	return write(i,root,cfg,[]File{file,{Path:"config/schema/"+name+".json",Content:append(snapshot,'\n')}})
}
