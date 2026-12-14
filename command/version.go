package command

import (
	"context"
	"fmt"
	"runtime"
	"runtime/debug"

	"github.com/gabrielsouto/vereda/console"
)

const moduleName = "github.com/gabrielsouto/vereda"

// Version registra o comando que informa a versão do Vereda usada no binário.
func Version(app *console.Program) error {
	return app.Register(console.Command{
		Name: "version", Summary: "Mostra a versão do Vereda.",
		Options: []console.Option{
			{Name: "verbose", Short: "v", Boolean: true, Help: "Mostra também o runtime Go"},
			{Name: "quiet", Short: "q", Boolean: true, Help: "Oculta a saída normal"},
		},
		Run: func(_ context.Context, i *console.Invocation) error {
			if i.Bool("quiet") {
				return nil
			}
			version := "(devel)"
			if build, ok := debug.ReadBuildInfo(); ok {
				version = frameworkVersion(build)
			}
			if _, err := fmt.Fprintln(i.Out(), version); err != nil {
				return err
			}
			if i.Bool("verbose") {
				_, err := fmt.Fprintf(i.Out(), "Go: %s (%s/%s)\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
				return err
			}
			return nil
		},
	})
}

func frameworkVersion(build *debug.BuildInfo) string {
	for _, module := range append([]*debug.Module{&build.Main}, build.Deps...) {
		if module.Path == moduleName {
			if module.Replace != nil {
				module = module.Replace
			}
			if module.Version != "" {
				return module.Version
			}
			break
		}
	}
	return "(devel)"
}
