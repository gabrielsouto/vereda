package i18n

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/cache"
	"golang.org/x/text/language"
)

// Settings reúne o tradutor e o fuso efetivos da aplicação.
type Settings struct {
	Translator Translator
	Location   *time.Location
}

type settingsKey struct{}

// WithSettings disponibiliza a configuração de idioma na requisição.
func WithSettings(ctx context.Context, settings Settings) context.Context {
	return context.WithValue(ctx, settingsKey{}, settings)
}

// FromContext obtém a configuração de idioma da aplicação.
func FromContext(ctx context.Context) (Settings, bool) {
	settings, ok := ctx.Value(settingsKey{}).(Settings)
	return settings, ok
}

// ParseLocale aceita tags BCP 47 e nomes usados pelo Cake, como pt_BR.
func ParseLocale(name string) (language.Tag, error) {
	if name == "" {
		return language.Und, fmt.Errorf("i18n: locale vazio")
	}
	return language.Parse(strings.ReplaceAll(name, "_", "-"))
}

// LoadCatalog lê arquivos <locale>/<domínio>.po. O cache pode guardar a
// análise de cada arquivo, identificada por seu conteúdo.
func LoadCatalog(ctx context.Context, source fs.FS, parsed *cache.Cache) (Catalog, error) {
	catalog := make(Catalog)
	err := fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.Type().IsRegular() || path.Ext(name) != ".po" {
			return nil
		}
		locale, file, ok := strings.Cut(name, "/")
		if !ok || strings.Contains(file, "/") || file == ".po" {
			return fmt.Errorf("i18n: caminho inválido %q, use <locale>/<domínio>.po", name)
		}
		tag, err := ParseLocale(locale)
		if err != nil {
			return fmt.Errorf("i18n: locale de %q: %w", name, err)
		}
		data, err := fs.ReadFile(source, name)
		if err != nil {
			return err
		}
		parse := func(context.Context) (*File, error) { return ParsePO(bytes.NewReader(data)) }
		var messages *File
		if parsed == nil {
			messages, err = parse(ctx)
		} else {
			key := fmt.Sprintf("gettext-v1_%x", sha256.Sum256(data))
			messages, err = cache.Remember(ctx, parsed, key, parse)
		}
		if err == nil {
			err = catalog.AddFile(tag, strings.TrimSuffix(file, ".po"), messages)
		}
		if err != nil {
			return fmt.Errorf("i18n: %q: %w", name, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return catalog, nil
}
