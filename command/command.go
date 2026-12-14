// Package command traz comandos de manutenção prontos para o console da
// aplicação, como os do namespace Cake\Command: listar e conferir rotas,
// operar as configurações de cache, montar e limpar o cache de esquema e
// extrair mensagens traduzíveis. Cada função registra um grupo de comandos
// e recebe o que eles precisam por funções chamadas só na execução, para o
// console não montar a aplicação inteira ao listar a ajuda.
package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/schema"
	"github.com/gabrielsouto/vereda/web"
)

func register(app *console.Program, commands ...console.Command) error {
	for _, c := range commands {
		if err := app.Register(c); err != nil {
			return err
		}
	}
	return nil
}

func registerMaintenance(app *console.Program, commands ...console.Command) error {
	for n := range commands {
		commands[n].Options = append(commands[n].Options,
			console.Option{Name: "quiet", Short: "q", Boolean: true, Help: "Oculta a saída normal"},
			console.Option{Name: "verbose", Short: "v", Boolean: true, Help: "Mostra detalhes da operação"})
	}
	return register(app, commands...)
}

func maintenanceOutput(i *console.Invocation) io.Writer {
	if i.Bool("quiet") {
		return io.Discard
	}
	return i.Out()
}

// Routes registra listagem, conferência e geração de URLs, como os comandos
// "bin/cake routes". A listagem aceita também "routes list". routes devolve
// os ServeMux da aplicação na ordem do despacho: quando um deles encaminha
// o restante a outro, a conferência tenta o seguinte.
func Routes(app *console.Program, routes func() ([]*http.ServeMux, error)) error {
	return RoutesContext(app, func(context.Context) ([]*http.ServeMux, error) { return routes() })
}

// RoutesContext propaga o cancelamento da execução ao bootstrap dos plugins.
func RoutesContext(app *console.Program, routes func(context.Context) ([]*http.ServeMux, error)) error {
	if err := registerMaintenance(app,
		console.Command{
			Name: "routes list", Summary: "Lista as rotas com nome.",
			Options: []console.Option{
				{Name: "prefix", Help: "Só rotas cujo nome começa com o prefixo, como admin:"},
				{Name: "sort", Help: "Ordena pelo nome", Boolean: true},
			},
			Run: func(ctx context.Context, i *console.Invocation) error {
				muxes, err := routes(ctx)
				if err != nil {
					return err
				}
				var list []web.RouteInfo
				for _, mux := range muxes {
					list = append(list, web.Routes(mux)...)
				}
				list = slices.DeleteFunc(list, func(r web.RouteInfo) bool { return !strings.HasPrefix(r.Name, i.Option("prefix")) })
				if i.Bool("sort") {
					slices.SortStableFunc(list, func(a, b web.RouteInfo) int { return strings.Compare(a.Name, b.Name) })
				}
				w := tabwriter.NewWriter(maintenanceOutput(i), 0, 0, 2, ' ', 0)
				fmt.Fprintln(w, "Route name\tURI template\tHost\tPrefix\tController\tAction\tMethod(s)")
				for _, r := range list {
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Name, r.Path, r.Host,
						r.Destination.Prefix, r.Destination.Controller, r.Destination.Action, r.Method)
				}
				return w.Flush()
			},
		},
		console.Command{
			Name: "routes check", Summary: "Mostra a rota com nome que atende o endereço.",
			Arguments: []console.Argument{{Name: "url", Help: "Caminho ou URL absoluta", Required: true}},
			Options:   []console.Option{{Name: "method", Help: "Método HTTP", Default: http.MethodGet}},
			Run: func(ctx context.Context, i *console.Invocation) error {
				muxes, err := routes(ctx)
				if err != nil {
					return err
				}
				target := i.Argument("url")
				var route web.RouteInfo
				var params map[string]string
				err = web.ErrNoRoute
				for _, mux := range muxes {
					route, params, err = web.MatchRoute(mux, strings.ToUpper(i.Option("method")), target)
					if !errors.Is(err, web.ErrNoRoute) {
						break
					}
				}
				if errors.Is(err, web.ErrNoRoute) {
					return fmt.Errorf("%q não corresponde a nenhuma rota com nome", target)
				}
				if err != nil {
					return err
				}
				encoded, err := json.Marshal(params)
				if err != nil {
					return err
				}
				w := tabwriter.NewWriter(maintenanceOutput(i), 0, 0, 2, ' ', 0)
				fmt.Fprintln(w, "Route name\tURI template\tParams")
				fmt.Fprintf(w, "%s\t%s\t%s\n", route.Name, route.Path, encoded)
				return w.Flush()
			},
		},
		routesGenerate(routes),
	); err != nil {
		return err
	}
	return app.DefaultSubcommand("routes list")
}

// Cache registra "cache list", "cache clear", "cache clear_all" e
// "cache clear_group", como os comandos homônimos do CakePHP. Nome ou grupo
// desconhecido termina com erro.
func Cache(app *console.Program, registry func() (*cache.Registry, error)) error {
	withRegistry := func(run func(context.Context, *cache.Registry, *console.Invocation) error) func(context.Context, *console.Invocation) error {
		return func(ctx context.Context, i *console.Invocation) error {
			r, err := registry()
			if err != nil {
				return err
			}
			return run(ctx, r, i)
		}
	}
	clear := func(ctx context.Context, r *cache.Registry, w io.Writer, name string) error {
		c, ok := r.Get(name)
		if !ok {
			return fmt.Errorf("a configuração de cache %q não existe", name)
		}
		if err := c.Clear(ctx); err != nil {
			return fmt.Errorf("cache %s: %w", name, err)
		}
		_, err := fmt.Fprintf(w, "Cleared %s cache\n", name)
		return err
	}
	return registerMaintenance(app,
		console.Command{
			Name: "cache list", Summary: "Lista as configurações de cache.",
			Run: withRegistry(func(_ context.Context, r *cache.Registry, i *console.Invocation) error {
				for _, name := range r.Names() {
					if _, err := fmt.Fprintln(maintenanceOutput(i), "- "+name); err != nil {
						return err
					}
				}
				return nil
			}),
		},
		console.Command{
			Name: "cache clear", Summary: "Limpa uma configuração de cache.",
			Arguments: []console.Argument{{Name: "name", Help: "Nome da configuração", Required: true}},
			Run: withRegistry(func(ctx context.Context, r *cache.Registry, i *console.Invocation) error {
				return clear(ctx, r, maintenanceOutput(i), i.Argument("name"))
			}),
		},
		console.Command{
			Name: "cache clear_all", Summary: "Limpa todas as configurações de cache.",
			Run: withRegistry(func(ctx context.Context, r *cache.Registry, i *console.Invocation) error {
				var errs []error
				for _, name := range r.Names() {
					errs = append(errs, clear(ctx, r, maintenanceOutput(i), name))
				}
				return errors.Join(errs...)
			}),
		},
		console.Command{
			Name: "cache clear_group", Summary: "Invalida um grupo de cache.",
			Arguments: []console.Argument{
				{Name: "group", Help: "Grupo declarado nas configurações", Required: true},
				{Name: "config", Help: "Só esta configuração"},
			},
			Run: withRegistry(func(ctx context.Context, r *cache.Registry, i *console.Invocation) error {
				group, name := i.Argument("group"), i.Argument("config")
				if name == "" {
					cleared, err := r.ClearGroup(ctx, group)
					if err != nil {
						return err
					}
					for _, n := range cleared {
						fmt.Fprintf(maintenanceOutput(i), "Group %s cleared in %s\n", group, n)
					}
					return nil
				}
				c, ok := r.Get(name)
				if !ok {
					return fmt.Errorf("a configuração de cache %q não existe", name)
				}
				if !slices.Contains(c.Groups, group) {
					return fmt.Errorf("a configuração %q não declara o grupo %q", name, group)
				}
				if err := c.ClearGroup(ctx, group); err != nil {
					return err
				}
				_, err := fmt.Fprintf(maintenanceOutput(i), "Group %s cleared in %s\n", group, name)
				return err
			}),
		},
	)
}

// SchemaCache registra "schema_cache build" e "schema_cache clear". Sem
// argumento, operam todas as tabelas da conexão. Com --verbose, build lista
// cada tabela gravada, como -v no CakePHP.
func SchemaCache(app *console.Program, open func(context.Context) (schema.Cached, func() error, error)) error {
	return SchemaCacheConnections(app, func(ctx context.Context, name string) (schema.Cached, func() error, error) {
		if name != "default" {
			return schema.Cached{}, nil, fmt.Errorf("conexão %q não configurada", name)
		}
		return open(ctx)
	})
}

// SchemaCacheConnections abre somente a conexão pedida por -c ou --connection.
func SchemaCacheConnections(app *console.Program, open func(context.Context, string) (schema.Cached, func() error, error)) error {
	table := console.Argument{Name: "table", Help: "Só esta tabela"}
	connection := console.Option{Name: "connection", Short: "c", Default: "default", Help: "Nome da conexão"}
	run := func(action func(context.Context, schema.Cached, *console.Invocation) error) func(context.Context, *console.Invocation) error {
		return func(ctx context.Context, i *console.Invocation) error {
			cached, closer, err := open(ctx, i.Option("connection"))
			if err != nil {
				return err
			}
			defer closer()
			return action(ctx, cached, i)
		}
	}
	return registerMaintenance(app,
		console.Command{
			Name: "schema_cache build", Summary: "Lê as tabelas da base e grava o esquema no cache.",
			Arguments: []console.Argument{table},
			Options:   []console.Option{connection},
			Run: run(func(ctx context.Context, c schema.Cached, i *console.Invocation) error {
				var tables []string
				if name := i.Argument("table"); name != "" {
					tables = []string{name}
				}
				built, err := c.Build(ctx, tables...)
				if err != nil {
					return err
				}
				if i.Bool("verbose") {
					for _, name := range built {
						// Mesma linha do SchemaCacheBuildCommand do Cake.
						fmt.Fprintln(maintenanceOutput(i), "Cached `"+name+"`")
					}
				}
				_, err = fmt.Fprintln(maintenanceOutput(i), "Cache build complete")
				return err
			}),
		},
		console.Command{
			Name: "schema_cache clear", Summary: "Remove o esquema guardado no cache.",
			Arguments: []console.Argument{table},
			Options:   []console.Option{connection},
			Run: run(func(ctx context.Context, c schema.Cached, i *console.Invocation) error {
				var tables []string
				if name := i.Argument("table"); name != "" {
					tables = []string{name}
				}
				if err := c.Clear(ctx, tables...); err != nil {
					return err
				}
				_, err := fmt.Fprintln(maintenanceOutput(i), "Cache clear complete")
				return err
			}),
		},
	)
}
