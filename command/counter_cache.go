package command

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/gabrielsouto/vereda/console"
)

// CounterRebuild recompõe uma associação registrada pelo modelo da aplicação.
// Uma página zero indica a recomputação de todas as páginas.
type CounterRebuild func(ctx context.Context, limit, page int) error

// CounterCache registra counter_cache com os nomes de modelos e associações
// que a aplicação disponibiliza para manutenção.
func CounterCache(app *console.Program, models map[string]map[string]CounterRebuild) error {
	for model, associations := range models {
		for assoc, rebuild := range associations {
			if rebuild == nil {
				return fmt.Errorf("%s.%s: recomputação de contadores ausente", model, assoc)
			}
		}
	}
	return app.Register(console.Command{
		Name: "counter_cache", Summary: "Recalcula os contadores de um modelo.",
		Arguments: []console.Argument{{Name: "model", Required: true, Help: "Modelo com contadores"}},
		Options: []console.Option{
			{Name: "assoc", Short: "a", Help: "Associação. Quando omitida, atualiza todas"},
			{Name: "limit", Short: "l", Default: "100", Help: "Quantidade de donos por página"},
			{Name: "page", Short: "p", Help: "Página a atualizar. Quando omitida, percorre todas"},
			{Name: "quiet", Short: "q", Boolean: true, Help: "Oculta o progresso"},
			{Name: "verbose", Short: "v", Boolean: true, Help: "Lista as associações atualizadas"},
		},
		Run: func(ctx context.Context, i *console.Invocation) error {
			model := i.Argument("model")
			associations := models[model]
			if len(associations) == 0 {
				return fmt.Errorf("modelo %q sem contadores registrados", model)
			}
			names := slices.Sorted(maps.Keys(associations))
			if assoc := i.Option("assoc"); assoc != "" {
				if _, ok := associations[assoc]; !ok {
					return fmt.Errorf("associação %q sem contadores no modelo %q", assoc, model)
				}
				names = []string{assoc}
			}
			limit, err := strconv.Atoi(i.Option("limit"))
			if err != nil || limit < 1 {
				return fmt.Errorf("--limit exige um inteiro positivo")
			}
			page := 0
			if value := i.Option("page"); value != "" {
				page, err = strconv.Atoi(value)
				if err != nil || page < 1 {
					return fmt.Errorf("--page exige um inteiro positivo")
				}
			}
			for _, name := range names {
				if err := associations[name](ctx, limit, page); err != nil {
					return fmt.Errorf("%s.%s: %w", model, name, err)
				}
				if i.Bool("verbose") && !i.Bool("quiet") {
					if _, err := fmt.Fprintf(i.Out(), "%s.%s\n", model, name); err != nil {
						return err
					}
				}
			}
			if i.Bool("quiet") {
				return nil
			}
			_, err = fmt.Fprintln(i.Out(), "Contadores atualizados.")
			return err
		},
	})
}
