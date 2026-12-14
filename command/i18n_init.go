package command

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gabrielsouto/vereda/console"
)

var localeName = regexp.MustCompile(`^[a-zA-Z]{2,8}(?:[-_][a-zA-Z0-9]{1,8})*$`)

// I18nInit registra a criação de catálogos PO a partir dos POT da aplicação.
// pluginLocales resolve o diretório de traduções de um plugin registrado.
func I18nInit(app *console.Program, locales string, pluginLocales func(string) (string, error)) error {
	return registerMaintenance(app, console.Command{
		Name: "i18n init", Summary: "Inicializa arquivos .po a partir dos catálogos .pot.",
		Arguments: []console.Argument{{Name: "language", Help: "Idioma, como pt_BR ou en"}},
		Options: []console.Option{
			{Name: "plugin", Short: "p", Help: "Plugin cujo catálogo será inicializado"},
			{Name: "source", Help: "Pasta com os arquivos .pot, sem pergunta interativa"},
		},
		Run: func(ctx context.Context, i *console.Invocation) error {
			language := i.Argument("language")
			if language == "" && i.Bool("quiet") {
				return fmt.Errorf("informe o idioma")
			}
			if language == "" {
				var err error
				language, err = i.Ask("Idioma (por exemplo, pt_BR): ")
				if err != nil {
					return err
				}
			}
			if !localeName.MatchString(language) {
				return fmt.Errorf("código de idioma inválido: %q", language)
			}
			defaultSource := locales
			if plugin := i.Option("plugin"); plugin != "" {
				if pluginLocales == nil {
					return fmt.Errorf("plugin %q não disponível", plugin)
				}
				var err error
				defaultSource, err = pluginLocales(plugin)
				if err != nil {
					return err
				}
			}
			source := i.Option("source")
			if source == "" && i.Bool("quiet") {
				source = defaultSource
			}
			if source == "" {
				var err error
				source, err = i.Ask(fmt.Sprintf("Qual pasta? [%s] ", defaultSource))
				if err != nil && !errors.Is(err, io.EOF) {
					return err
				}
				if source == "" {
					source = defaultSource
				}
			}
			return initPO(ctx, i, source, language)
		},
	})
}

func initPO(ctx context.Context, i *console.Invocation, source, language string) error {
	files, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(language, 0o755); err != nil {
		return err
	}
	written := 0
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !file.Type().IsRegular() || filepath.Ext(file.Name()) != ".pot" {
			continue
		}
		name := filepath.Join(language, strings.TrimSuffix(file.Name(), ".pot")+".po")
		_, err := root.Lstat(name)
		overwrite := err == nil
		if overwrite {
			if i.Bool("quiet") {
				continue
			}
			answer, err := i.Ask(name + " já existe. Sobrescrever? (y/n) ")
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			if !strings.EqualFold(answer, "y") {
				continue
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		body, err := root.ReadFile(file.Name())
		if err != nil {
			return err
		}
		target := name
		if overwrite {
			target = filepath.Join(language, ".po-"+rand.Text())
		}
		out, err := root.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, err = out.Write(body)
		if err = errors.Join(err, out.Close()); err != nil {
			_ = root.Remove(target)
			return err
		}
		if overwrite {
			if err := root.Rename(target, name); err != nil {
				_ = root.Remove(target)
				return err
			}
		}
		written++
	}
	_, err = fmt.Fprintf(maintenanceOutput(i), "Gerados %d arquivos .po em %s\n", written, filepath.Join(source, language))
	return err
}
