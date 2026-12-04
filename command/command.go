// Package command traz comandos de manutenção prontos para o console da
// aplicação, como os do namespace Cake\Command: listar e conferir rotas,
// operar as configurações de cache, montar e limpar o cache de esquema e
// extrair mensagens traduzíveis. Cada função registra um grupo de comandos
// e recebe o que eles precisam por funções chamadas só na execução, para o
// console não montar a aplicação inteira ao listar a ajuda.
package command

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/i18n"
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

// Routes registra listagem, conferência e geração de URLs, como os comandos
// "bin/cake routes". O console Go não deixa um nome ser comando e
// grupo ao mesmo tempo, por isso a listagem é "routes list". routes devolve
// os ServeMux da aplicação na ordem do despacho: quando um deles encaminha
// o restante a outro, a conferência tenta o seguinte.
func Routes(app *console.Program, routes func() ([]*http.ServeMux, error)) error {
	return register(app,
		console.Command{
			Name: "routes list", Summary: "Lista as rotas com nome.",
			Options: []console.Option{
				{Name: "prefix", Help: "Só rotas cujo nome começa com o prefixo, como admin:"},
				{Name: "sort", Help: "Ordena pelo nome", Boolean: true},
			},
			Run: func(ctx context.Context, i *console.Invocation) error {
				muxes, err := routes()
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
				w := tabwriter.NewWriter(i.Out(), 0, 0, 2, ' ', 0)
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
				muxes, err := routes()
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
				w := tabwriter.NewWriter(i.Out(), 0, 0, 2, ' ', 0)
				fmt.Fprintln(w, "Route name\tURI template\tParams")
				fmt.Fprintf(w, "%s\t%s\t%s\n", route.Name, route.Path, encoded)
				return w.Flush()
			},
		},
		routesGenerate(routes),
	)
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
	return register(app,
		console.Command{
			Name: "cache list", Summary: "Lista as configurações de cache.",
			Run: withRegistry(func(_ context.Context, r *cache.Registry, i *console.Invocation) error {
				for _, name := range r.Names() {
					if _, err := fmt.Fprintln(i.Out(), "- "+name); err != nil {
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
				return clear(ctx, r, i.Out(), i.Argument("name"))
			}),
		},
		console.Command{
			Name: "cache clear_all", Summary: "Limpa todas as configurações de cache.",
			Run: withRegistry(func(ctx context.Context, r *cache.Registry, i *console.Invocation) error {
				var errs []error
				for _, name := range r.Names() {
					errs = append(errs, clear(ctx, r, i.Out(), name))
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
						fmt.Fprintf(i.Out(), "Group %s cleared in %s\n", group, n)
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
				_, err := fmt.Fprintf(i.Out(), "Group %s cleared in %s\n", group, name)
				return err
			}),
		},
	)
}

// SchemaCache registra "schema_cache build" e "schema_cache clear". Sem
// argumento, operam todas as tabelas da conexão. Com --verbose, build lista
// cada tabela gravada, como -v no CakePHP.
func SchemaCache(app *console.Program, open func(context.Context) (schema.Cached, func() error, error)) error {
	table := console.Argument{Name: "table", Help: "Só esta tabela"}
	run := func(action func(context.Context, schema.Cached, *console.Invocation) error) func(context.Context, *console.Invocation) error {
		return func(ctx context.Context, i *console.Invocation) error {
			cached, closer, err := open(ctx)
			if err != nil {
				return err
			}
			defer closer()
			return action(ctx, cached, i)
		}
	}
	return register(app,
		console.Command{
			Name: "schema_cache build", Summary: "Lê as tabelas da base e grava o esquema no cache.",
			Arguments: []console.Argument{table},
			Options:   []console.Option{{Name: "verbose", Help: "Lista as tabelas gravadas", Boolean: true}},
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
						fmt.Fprintln(i.Out(), "Cached `"+name+"`")
					}
				}
				_, err = fmt.Fprintln(i.Out(), "Cache build complete")
				return err
			}),
		},
		console.Command{
			Name: "schema_cache clear", Summary: "Remove o esquema guardado no cache.",
			Arguments: []console.Argument{table},
			Run: run(func(ctx context.Context, c schema.Cached, i *console.Invocation) error {
				var tables []string
				if name := i.Argument("table"); name != "" {
					tables = []string{name}
				}
				if err := c.Clear(ctx, tables...); err != nil {
					return err
				}
				_, err := fmt.Fprintln(i.Out(), "Cache clear complete")
				return err
			}),
		},
	)
}

// I18nExtract registra "i18n extract": lê o código Go das pastas de --paths
// e grava um <domínio>.pot por domínio em --output, como
// "bin/cake i18n extract". Um arquivo existente só é trocado com
// --overwrite ou com a confirmação "y" na pergunta.
func I18nExtract(app *console.Program) error {
	return app.Register(console.Command{
		Name: "i18n extract", Summary: "Extrai as mensagens traduzíveis para arquivos .pot.",
		Options: []console.Option{
			{Name: "paths", Help: "Pastas separadas por vírgula", Default: "."},
			{Name: "output", Help: "Pasta dos arquivos .pot", Default: "locales"},
			{Name: "overwrite", Help: "Sobrescreve arquivos existentes sem perguntar", Boolean: true},
		},
		Run: func(ctx context.Context, i *console.Invocation) error {
			domains := map[string]*i18n.File{}
			for _, dir := range strings.Split(i.Option("paths"), ",") {
				dir = strings.TrimSpace(dir)
				if info, err := os.Stat(dir); err != nil || !info.IsDir() {
					return fmt.Errorf("a pasta %q não existe", dir)
				}
				found, err := i18n.Extract(os.DirFS(dir), ".")
				if err != nil {
					return err
				}
				for domain, file := range found {
					target := domains[domain]
					if target == nil {
						target = &i18n.File{Header: file.Header}
						domains[domain] = target
					}
					for _, entry := range file.Entries {
						for j, ref := range entry.References {
							entry.References[j] = filepath.ToSlash(filepath.Join(dir, ref))
						}
						if existing, ok := target.Find(entry.Context, entry.ID); ok {
							existing.References = append(existing.References, entry.References...)
							continue
						}
						target.Entries = append(target.Entries, entry)
					}
				}
			}
			for _, file := range domains {
				slices.SortFunc(file.Entries, func(a, b i18n.Entry) int {
					return cmp.Or(strings.Compare(a.Context, b.Context), strings.Compare(a.ID, b.ID))
				})
			}
			output := i.Option("output")
			if err := os.MkdirAll(output, 0o755); err != nil {
				return err
			}
			for _, domain := range slices.Sorted(maps.Keys(domains)) {
				name := filepath.Join(output, domain+".pot")
				if _, err := os.Stat(name); err == nil && !i.Bool("overwrite") {
					answer, err := i.Ask(name + " já existe. Sobrescrever? (y/n) ")
					if err != nil && !errors.Is(err, io.EOF) {
						return err
					}
					if !strings.EqualFold(strings.TrimSpace(answer), "y") {
						fmt.Fprintf(i.Out(), "Ignorado: %s\n", name)
						continue
					}
				}
				file, err := os.Create(name)
				if err != nil {
					return err
				}
				_, err = domains[domain].WriteTo(file)
				if closeErr := file.Close(); err == nil {
					err = closeErr
				}
				if err != nil {
					return err
				}
				fmt.Fprintf(i.Out(), "Gravado: %s (%d mensagens)\n", name, len(domains[domain].Entries))
			}
			return nil
		},
	})
}
