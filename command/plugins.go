package command

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/gabrielsouto/vereda/app"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gofrs/flock"
)

// Plugins registra a descoberta e ativação dos plugins compilados na aplicação.
func Plugins(program *console.Program, available []app.Plugin, file string, debug func() (bool, error)) error {
	names := make([]string, 0, len(available))
	for _, plugin := range available {
		names = append(names, plugin.Name)
	}
	slices.Sort(names)
	read := func() (app.PluginConfig, error) {
		return app.ReadPlugins(os.DirFS(filepath.Dir(file)), filepath.Base(file))
	}
	write := func(ctx context.Context, i *console.Invocation, enable bool) (err error) {
		name := i.Argument("name")
		if enable && !slices.Contains(names, name) && !i.Bool("optional") {
			return fmt.Errorf("plugin %q não está registrado na aplicação", name)
		}
		lock := flock.New(file+".lock", flock.SetPermissions(0o600))
		locked, err := lock.TryLockContext(ctx, 30*time.Millisecond)
		if err != nil {
			return err
		}
		if !locked {
			return fmt.Errorf("plugin: bloqueio da configuração indisponível")
		}
		defer func() { err = errors.Join(err, lock.Unlock()) }()
		cfg, err := read()
		if err != nil {
			return err
		}
		if !enable {
			if _,ok:=cfg[name];!ok{return fmt.Errorf("plugin %q não está configurado",name)}
			delete(cfg,name)
		} else {
			current:=app.PluginSettings{Enabled:true,Environment:i.Option("environment"),EntryPoint:i.Option("entry-point"),Optional:i.Bool("optional"),
				NoBootstrap:i.Bool("no-bootstrap"),NoConsole:i.Bool("no-console"),NoMiddleware:i.Bool("no-middleware"),NoRoutes:i.Bool("no-routes"),NoServices:i.Bool("no-services"),NoEvents:i.Bool("no-events")}
			if i.Bool("only-debug"){
				if current.Environment=="production"{return fmt.Errorf("plugin: only-debug conflita com production")}
				current.Environment="development"
			}
			if i.Bool("only-cli"){
				if current.EntryPoint=="web"{return fmt.Errorf("plugin: only-cli conflita com web")}
				current.EntryPoint="cli"
			}
			cfg[name]=current
		}
		for _, debug := range []bool{false, true} {
			for _, cli := range []bool{false, true} {
				if _, err := app.SelectPlugins(available, cfg, debug, cli); err != nil {
					return err
				}
			}
		}
		return app.WritePlugins(file, cfg)
	}
	pluginArg := []console.Argument{{Name: "name", Help: "Nome do plugin compilado", Required: true, Choices: names}}
	entryPoint := console.Option{Name: "entry-point", Help: "Entrada em que o plugin é carregado", Choices: []string{"all", "web", "cli"}}
	commands := []console.Command{
		{Name: "plugin list", Summary: "Lista os plugins compilados na aplicação.",
			Run: func(_ context.Context, i *console.Invocation) error {
				for _, name := range names {
					if _, err := fmt.Fprintln(i.Out(), name); err != nil {
						return err
					}
				}
				return nil
			}},
		{Name: "plugin loaded", Summary: "Lista os plugins ativos na entrada e no ambiente atuais.",
			Options: []console.Option{{Name: "entry-point", Default: "web", Choices: []string{"web", "cli"}, Help: "Entrada a consultar"}},
			Run: func(_ context.Context, i *console.Invocation) error {
				cfg, err := read()
				if err != nil {
					return err
				}
				dev, err := debug()
				if err != nil {
					return err
				}
				selected, err := app.SelectPlugins(available, cfg, dev, i.Option("entry-point") == "cli")
				if err != nil {
					return err
				}
				for _, plugin := range selected {
					if _, err := fmt.Fprintln(i.Out(), plugin.Name); err != nil {
						return err
					}
				}
				return nil
			}},
		{Name: "plugin load", Summary: "Ativa um plugin compilado na aplicação.", Arguments: pluginArg,
			Options: []console.Option{
				{Name: "environment", Help: "Ambiente em que o plugin é carregado", Choices: []string{"all", "development", "production"}},
				entryPoint,
				{Name:"only-debug",Boolean:true},{Name:"only-cli",Boolean:true},{Name:"optional",Boolean:true},
				{Name:"no-bootstrap",Boolean:true},{Name:"no-console",Boolean:true},{Name:"no-middleware",Boolean:true},{Name:"no-routes",Boolean:true},{Name:"no-services",Boolean:true},{Name:"no-events",Boolean:true},
			},
			Run: func(ctx context.Context, i *console.Invocation) error { return write(ctx, i, true) }},
		{Name: "plugin unload", Summary: "Desativa um plugin compilado na aplicação.", Arguments: pluginArg,
			Run: func(ctx context.Context, i *console.Invocation) error { return write(ctx, i, false) }},
	}
	for _, cmd := range commands {
		if err := program.Register(cmd); err != nil {
			return err
		}
	}
	for _, plugin := range available {
		for _, cmd := range plugin.Commands {
			if cmd.Run == nil {
				return fmt.Errorf("plugin %q: comando %q sem execução", plugin.Name, cmd.Name)
			}
			run := cmd.Run
			cmd.Run = func(ctx context.Context, i *console.Invocation) error {
				cfg, err := read()
				if err != nil {
					return err
				}
				dev, err := debug()
				if err != nil {
					return err
				}
				selected, err := app.SelectPlugins(available, cfg, dev, true)
				if err != nil {
					return err
				}
				if !slices.ContainsFunc(selected, func(active app.Plugin) bool { return active.Name == plugin.Name && !cfg[active.Name].NoConsole }) {
					return fmt.Errorf("plugin %q desativado neste console", plugin.Name)
				}
				return run(ctx, i)
			}
			if err := program.Register(cmd); err != nil {
				return err
			}
		}
	}
	return nil
}

// PluginAssets registra a publicação de arquivos para o webroot da aplicação.
func PluginAssets(program *console.Program, plugins []app.Plugin, webroot string) error {
	available := make(map[string]app.Plugin)
	for _, plugin := range plugins {
		if plugin.Assets != nil || plugin.AssetDirectory != "" {
			available[plugin.Name] = plugin
		}
	}
	var names []string
	for name := range available {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, op := range []string{"copy", "symlink", "remove"} {
		if err := program.Register(console.Command{
			Name:      "plugin assets " + op,
			Summary:   "Gerencia arquivos públicos de um plugin.",
			Arguments: []console.Argument{{Name: "name", Help: "Nome do plugin; vazio processa todos os registrados com assets", Choices: names}},
			Options: assetOptions(op),
			Run: func(ctx context.Context, i *console.Invocation) error {
				selected:=names
				if name:=i.Argument("name");name!=""{
					if _,ok:=available[name];!ok{return fmt.Errorf("plugin %q não tem assets registrados",name)}
					selected=[]string{name}
				}
				for _,name:=range selected{
					plugin:=available[name]
					if op=="remove"{if err:=app.RemovePublishedAssets(ctx,webroot,plugin);err!=nil{return err};continue}
					method,err:=app.PublishAssetsWithOptions(ctx,webroot,plugin,app.AssetPublishOptions{
						Symlink:op=="symlink",Relative:i.Bool("relative"),Overwrite:i.Bool("overwrite"),SkipExisting:true,
					})
					if err!=nil{return err}
					if _,err=fmt.Fprintf(i.Out(),"%s\t%s\n",name,method);err!=nil{return err}
				}
				return nil
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

func assetOptions(op string)[]console.Option{
 if op=="remove"{return nil}
 options:=[]console.Option{{Name:"overwrite",Boolean:true,Help:"Substitui publicação gerenciada existente"}}
 if op=="symlink"{options=append(options,console.Option{Name:"relative",Boolean:true,Help:"Cria link relativo quando suportado"})}
 return options
}
