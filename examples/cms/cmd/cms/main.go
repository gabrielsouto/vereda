// Comando de console do CMS. Execute com "go run ./cmd/cms --help".
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	program, err := newProgram()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(console.ExitError)
	}
	os.Exit(program.ExecuteCLI(ctx, os.Args[1:], console.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}))
}

func newProgram() (*console.Program, error) {
	app := console.New("cms")
	authors := []string{"all", "lia", "rui"}
	author := console.Argument{Name: "author", Help: "Autor do catálogo", Required: true, Choices: authors}
	format := console.Option{Name: "format", Help: "Formato da saída", Default: "text", Choices: []string{"text", "json"}}
	if err := app.Register(console.Command{
		Name: "catalog list", Summary: "Lista artigos do catálogo.",
		Arguments: []console.Argument{author}, Run: list,
		Options: []console.Option{format, {Name: "cached", Help: "Usa o cache catalog e informa hit ou miss", Boolean: true}},
	}); err != nil {
		return nil, err
	}
	author.Required = false
	if err := app.Register(console.Command{
		Name: "catalog preview", Summary: "Escolhe o autor e executa a listagem.",
		Arguments: []console.Argument{author}, Options: []console.Option{format},
		Run: func(ctx context.Context, invocation *console.Invocation) error {
			selected := invocation.Argument("author")
			if selected == "" {
				if err := ctx.Err(); err != nil {
					return err
				}
				answer, err := invocation.Ask("Autor (all, lia, rui): ")
				if err != nil {
					return fmt.Errorf("leitura do autor: %w", err)
				}
				selected = answer
			}
			return invocation.Call(ctx, "catalog", "list", selected, "--format", invocation.Option("format"))
		},
	}); err != nil {
		return nil, err
	}
	if err := registerLock(app); err != nil {
		return nil, err
	}
	if err := registerMail(app); err != nil {
		return nil, err
	}
	if err := registerQueue(app); err != nil {
		return nil, err
	}
	if err := registerSearch(app); err != nil {
		return nil, err
	}
	return app, nil
}

type summary struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

func list(ctx context.Context, invocation *console.Invocation) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	db, err := data.Open(ctx)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	articles := table.NewArticles(db.Queries, db.Dialect)
	query := articles.Find().OrderByID()
	if name := invocation.Argument("author"); name != "all" {
		query = query.With(articles.OwnedBy(name + "@example.org"))
	}
	var trace *cache.Trace
	if invocation.Bool("cached") {
		catalog, err := data.CatalogCache()
		if err != nil {
			return err
		}
		ctx, trace = cache.WithTrace(ctx)
		query = query.Cache(catalog, "catalog_"+invocation.Argument("author"))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return err
	}
	if trace != nil {
		state := "miss"
		if lookups := trace.Lookups(); len(lookups) > 0 && lookups[0].Hit {
			state = "hit"
		}
		fmt.Fprintln(invocation.Err(), "cache: "+state)
	}
	if invocation.Option("format") == "json" {
		items := make([]summary, 0, len(rows))
		for _, row := range rows {
			items = append(items, summary{row.ID, row.Title})
		}
		return json.NewEncoder(invocation.Out()).Encode(items)
	}
	for _, row := range rows {
		if _, err := fmt.Fprintf(invocation.Out(), "%d\t%s\n", row.ID, row.Title); err != nil {
			return err
		}
	}
	return nil
}
