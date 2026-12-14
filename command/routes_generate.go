package command

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/web"
)

func routesGenerate(routes func(context.Context) ([]*http.ServeMux, error)) console.Command {
	return console.Command{
		Name: "routes generate", Summary: "Gera uma URL por nome de rota ou destino.",
		Arguments: []console.Argument{{
			Name: "parameters", Required: true, Repeated: true,
			Help: "Pares chave:valor e parâmetros posicionais, como controller:Articles action:view primeira-pauta",
		}},
		Run: func(ctx context.Context, i *console.Invocation) error {
			params := make(map[string]string)
			var positional []string
			for _, word := range i.Repeated() {
				key, value, ok := strings.Cut(word, ":")
				if ok {
					params[key] = value
				} else {
					positional = append(positional, word)
				}
			}
			take := func(key string) string {
				value := params[key]
				delete(params, key)
				return value
			}
			name := take("_name")
			destination := web.Destination{Controller: take("controller"), Action: take("action"), Prefix: take("prefix")}
			query, err := url.ParseQuery(take("?"))
			if err != nil {
				return fmt.Errorf("query inválida: %w", err)
			}
			options := web.RouteURL{Params: params, Query: query, Host: take("_host"), Scheme: take("_scheme"), Extension: take("_ext")}
			fragment := take("#")
			if take("_full") == "true" && options.Scheme == "" {
				options.Scheme = "http"
			}
			muxes, err := routes(ctx)
			if err != nil {
				return err
			}
			for _, mux := range muxes {
				target, err := web.GenerateRoute(mux, name, destination, options, positional)
				if errors.Is(err, web.ErrNoRoute) {
					continue
				}
				if err != nil {
					return err
				}
				if fragment != "" {
					target += (&url.URL{Fragment: fragment}).String()
				}
				_, err = fmt.Fprintf(maintenanceOutput(i), "> %s\n", target)
				return err
			}
			return fmt.Errorf("nenhuma rota aceita os parâmetros: %w", web.ErrNoRoute)
		},
	}
}
