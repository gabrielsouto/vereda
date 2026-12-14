package command

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/i18n"
)

// I18nExtract registra "i18n extract": lê o código Go das pastas de --paths
// e grava um <domínio>.pot por domínio em --output, como
// "bin/cake i18n extract". Um arquivo existente só é trocado com
// --overwrite ou com a confirmação "y" na pergunta.
func I18nExtract(app *console.Program) error {
	return i18nExtract(app, "locales", nil)
}

// I18n registra extract e init com o mesmo diretório de catálogos. Cada
// plugin mantém seus catálogos em resources/locales sob a raiz registrada.
func I18n(app *console.Program, locales string, pluginRoot func(string) (string, error)) error {
	if err := i18nExtract(app, locales, pluginRoot); err != nil {
		return err
	}
	if pluginRoot == nil {
		return I18nInit(app, locales, nil)
	}
	return I18nInit(app, locales, func(name string) (string, error) {
		root, err := pluginRoot(name)
		if err != nil {
			return "", err
		}
		return filepath.Join(root, "resources", "locales"), nil
	})
}

func i18nExtract(app *console.Program, locales string, pluginRoot func(string) (string, error)) error {
	return registerMaintenance(app, console.Command{
		Name: "i18n extract", Summary: "Extrai as mensagens traduzíveis para arquivos .pot.",
		Options: []console.Option{
			{Name: "app", Help: "Diretório da aplicação", Default: "."},
			{Name: "paths", Help: "Pastas separadas por vírgula"},
			{Name: "files", Help: "Arquivos separados por vírgula"},
			{Name: "exclude", Help: "Nomes de pastas a ignorar, separados por vírgula"},
			{Name: "exclude-plugins", Boolean: true, Help: "Ignora a pasta plugins da aplicação"},
			{Name: "extract-core", Choices: []string{"yes", "no"}, Default: "no", Help: "Inclui as fontes do Vereda"},
			{Name: "plugin", Short: "p", Help: "Plugin registrado na aplicação"},
			{Name: "merge", Choices: []string{"yes", "no"}, Default: "no", Help: "Une os domínios em default.pot"},
			{Name: "no-location", Boolean: true, Help: "Omite as referências a arquivo e linha"},
			{Name: "marker-error", Boolean: true, Help: "Mostra detalhes dos marcadores não literais"},
			{Name: "output", Help: "Pasta dos arquivos .pot"},
			{Name: "overwrite", Help: "Sobrescreve arquivos existentes sem perguntar", Boolean: true},
		},
		Run: func(ctx context.Context, i *console.Invocation) error {
			domains := map[string]*i18n.File{}
			root, output := i.Option("app"), i.Option("output")
			if plugin := i.Option("plugin"); plugin != "" {
				if pluginRoot == nil {
					return fmt.Errorf("plugin %q não disponível", plugin)
				}
				var err error
				root, err = pluginRoot(plugin)
				if err != nil {
					return err
				}
				if output == "" {
					output = filepath.Join(root, "resources", "locales")
				}
			}
			if output == "" {
				output = locales
				if !filepath.IsAbs(locales) {
					output = filepath.Join(root, locales)
				}
			}
			list := func(key string) []string {
				return strings.FieldsFunc(i.Option(key), func(r rune) bool { return r == ',' })
			}
			options := i18n.Extractor{Exclude: list("exclude")}
			if i.Bool("exclude-plugins") && i.Option("plugin") == "" {
				options.Exclude = append(options.Exclude, "plugins")
			}
			sources := list("files")
			filesOnly := len(sources) > 0
			if !filesOnly {
				sources = list("paths")
				if len(sources) == 0 {
					sources = []string{root}
				}
			}
			var core string
			if !filesOnly && i.Option("extract-core") == "yes" {
				cmd := exec.CommandContext(ctx, "go", "list", "-m", "-f", "{{.Dir}}", "github.com/gabrielsouto/vereda")
				cmd.Dir = i.Option("app")
				data, err := cmd.Output()
				if err != nil || strings.TrimSpace(string(data)) == "" {
					return fmt.Errorf("não foi possível localizar o módulo do Vereda")
				}
				core = strings.TrimSpace(string(data))
				sources = append(sources, core)
			}
			markers := 0
			seen := make(map[string]bool)
			for _, source := range sources {
				if err := ctx.Err(); err != nil {
					return err
				}
				dir, base := strings.TrimSpace(source), "."
				absolute, err := filepath.Abs(dir)
				if err != nil {
					return err
				}
				if seen[absolute] {
					continue
				}
				seen[absolute] = true
				info, err := os.Stat(dir)
				if err != nil || info.IsDir() == filesOnly {
					return fmt.Errorf("a fonte %q não existe ou é de tipo incompatível", dir)
				}
				if filesOnly {
					base = filepath.Base(dir)
					dir = filepath.Dir(dir)
				}
				extractor := options
				if dir == core {
					// Os exemplos são módulos separados, com seus próprios catálogos.
					extractor.Exclude = append(slices.Clone(options.Exclude), "examples")
				}
				extractor.MarkerError = func(file string, line int, method string) {
					if dir != core { markers++ }
					if i.Bool("marker-error") {
						fmt.Fprintf(i.Err(), "%s:%d: %s exige textos literais\n", filepath.Join(dir, file), line, method)
					}
				}
				found, err := extractor.Extract(os.DirFS(dir), base)
				if err != nil {
					return err
				}
				if err := mergeMessages(domains, found, dir, i.Option("merge") == "yes", i.Bool("no-location")); err != nil {
					return err
				}
			}
			for _, file := range domains {
				slices.SortFunc(file.Entries, func(a, b i18n.Entry) int {
					return cmp.Or(strings.Compare(a.Context, b.Context), strings.Compare(a.ID, b.ID))
				})
			}
			if markers > 0 {
				fmt.Fprintf(i.Err(), "%d marcadores não literais ignorados\n", markers)
			}
			return writeMessages(ctx, i, output, domains)
		},
	})
}

func mergeMessages(domains, found map[string]*i18n.File, dir string, merge, noLocation bool) error {
	for _, original := range slices.Sorted(maps.Keys(found)) {
		domain, file := original, found[original]
		if merge || domain == "" {
			domain = "default"
		}
		if !filepath.IsLocal(domain) || strings.ContainsAny(domain, `/\:`) || domain == "." {
			return fmt.Errorf("domínio de tradução inválido %q", domain)
		}
		target := domains[domain]
		if target == nil {
			target = &i18n.File{Header: file.Header}
			domains[domain] = target
		}
		for _, entry := range file.Entries {
			if noLocation {
				entry.References = nil
			}
			for j, ref := range entry.References {
				entry.References[j] = filepath.ToSlash(filepath.Join(dir, ref))
			}
			if existing, ok := target.Find(entry.Context, entry.ID); ok {
				existing.References = append(existing.References, entry.References...)
				if existing.Plural == "" {
					existing.Plural = entry.Plural
				}
				continue
			}
			target.Entries = append(target.Entries, entry)
		}
	}
	return nil
}

func writeMessages(ctx context.Context, i *console.Invocation, output string, domains map[string]*i18n.File) error {
	if err := os.MkdirAll(output, 0o755); err != nil {
		return err
	}
	for _, domain := range slices.Sorted(maps.Keys(domains)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.Join(output, domain+".pot")
		if _, err := os.Stat(name); err == nil && !i.Bool("overwrite") {
			if i.Bool("quiet") {
				continue
			}
			answer, err := i.Ask(name + " já existe. Sobrescrever? (y/n) ")
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			if !strings.EqualFold(strings.TrimSpace(answer), "y") {
				fmt.Fprintf(maintenanceOutput(i), "Ignorado: %s\n", name)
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
		fmt.Fprintf(maintenanceOutput(i), "Gravado: %s (%d mensagens)\n", name, len(domains[domain].Entries))
	}
	return nil
}
