package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gabrielsouto/vereda/console"
)

// Check registra a formatação, a análise estática e os testes da aplicação.
func Check(app *console.Program) error {
	return app.Register(console.Command{
		Name: "check", Summary: "Confere formatação, go vet e testes do projeto.",
		Arguments: []console.Argument{{Name: "packages", Help: "Pacotes Go, por padrão ./..."}},
		Options:   []console.Option{{Name: "fix", Help: "Corrige a formatação antes de executar vet e testes", Boolean: true}},
		Run:       runCheck,
	})
}

func runCheck(ctx context.Context, i *console.Invocation) error {
	pattern := i.Argument("packages")
	if pattern == "" {
		pattern = "./..."
	}
	if strings.HasPrefix(pattern, "-") {
		return errors.New("check: informe um caminho ou padrão de pacote Go")
	}
	list := exec.CommandContext(ctx, "go", "list", "-json", pattern)
	list.Stderr = i.Err()
	data, err := list.Output()
	if err != nil {
		return fmt.Errorf("check: go list: %w", err)
	}
	packages := json.NewDecoder(bytes.NewReader(data))
	type packageFiles struct {
		Dir                                                          string
		GoFiles, CgoFiles, TestGoFiles, XTestGoFiles, IgnoredGoFiles []string
		Module                                                       *struct{ Main bool }
	}
	var selected []packageFiles
	for {
		var pkg packageFiles
		if err := packages.Decode(&pkg); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("check: ler lista de pacotes: %w", err)
		}
		if pkg.Module == nil || !pkg.Module.Main {
			return fmt.Errorf("check: pacote fora do projeto: %s", pkg.Dir)
		}
		selected = append(selected, pkg)
	}
	if len(selected) == 0 {
		return fmt.Errorf("check: nenhum pacote corresponde a %q", pattern)
	}
	unformatted := false
	for _, pkg := range selected {
		files := slices.Concat(pkg.GoFiles, pkg.CgoFiles, pkg.TestGoFiles, pkg.XTestGoFiles, pkg.IgnoredGoFiles)
		different, err := checkFormat(ctx, i.Out(), i.Err(), pkg.Dir, files, i.Bool("fix"))
		if err != nil {
			return err
		}
		unformatted = unformatted || different
	}
	if unformatted && !i.Bool("fix") {
		return errors.New("check: formatação pendente, execute check --fix")
	}
	for _, step := range []string{"vet", "test"} {
		cmd := exec.CommandContext(ctx, "go", step, pattern)
		cmd.Stdout, cmd.Stderr = i.Out(), i.Err()
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("check: go %s: %w", step, err)
		}
	}
	return nil
}

func checkFormat(ctx context.Context, out, diagnostics io.Writer, dir string, files []string, fix bool) (bool, error) {
	if len(files) == 0 {
		return false, nil
	}
	slices.Sort(files)
	args := []string{"-l"}
	if fix {
		args = append(args, "-w")
	}
	for _, file := range files {
		args = append(args, filepath.Join(dir, file))
	}
	cmd := exec.CommandContext(ctx, "gofmt", args...)
	cmd.Stderr = diagnostics
	output, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("check: gofmt: %w", err)
	}
	if _, err := out.Write(output); err != nil {
		return false, err
	}
	return len(output) > 0, nil
}
