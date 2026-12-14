package bake

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gabrielsouto/vereda/config"
)

// ConfigFile guarda as preferências do gerador na raiz do projeto.
const ConfigFile = "vereda-bake.json"

// manifestFile registra o hash do conteúdo que o bake gravou em cada arquivo.
const manifestFile = ".bake/manifest.json"

// Existing diz o que fazer com um arquivo que já existe.
type Existing string

const (
	// Skip mantém o arquivo existente, como o "n" padrão do Bake do Cake.
	Skip Existing = "skip"
	// Update regrava apenas os arquivos que ninguém editou desde a última
	// geração, conferindo o hash guardado no manifesto. Os editados ficam.
	Update Existing = "update"
	// Force sobrescreve tudo, como o --force do Cake.
	Force Existing = "force"
)

func (e Existing) valid() bool { return slices.Contains([]Existing{Skip, Update, Force}, e) }

// ProjectConfig é o vereda-bake.json. Campos ausentes ficam com o padrão.
type ProjectConfig struct {
	Module    string   `json:"module"`    // padrão: o module do go.mod
	Commands  string   `json:"commands"`  // pasta dos comandos de console
	Templates string   `json:"templates"`
	Themes map[string]string `json:"themes,omitempty"`
	Theme string `json:"theme,omitempty"` // pasta com templates que substituem os embutidos
	Existing  Existing `json:"existing"`  // política padrão para arquivos existentes
}

// LoadConfig lê a configuração do gerador na raiz de um projeto, em camadas:
// padrões, módulo do go.mod e vereda-bake.json, se existir.
func LoadConfig(root string) (ProjectConfig, error) {
	files := os.DirFS(root)
	layers := []config.Layer[ProjectConfig]{
		{Name: "padrões", Apply: func(c *ProjectConfig) error {
			c.Commands, c.Templates, c.Existing = "cmd/app", "bake/templates", Skip
			return nil
		}},
		{Name: "go.mod", Apply: func(c *ProjectConfig) error {
			module, err := ModulePath(filepath.Join(root, "go.mod"))
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			c.Module = module
			return err
		}},
	}
	if _, err := fs.Stat(files, ConfigFile); err == nil {
		layers = append(layers, config.JSON[ProjectConfig](files, ConfigFile))
	}
	layers = append(layers, config.Layer[ProjectConfig]{Name: "validação", Apply: func(c *ProjectConfig) error {
		if !c.Existing.valid() {
			return fmt.Errorf("existing deve ser skip, update ou force, não %q", c.Existing)
		}
		for name,dir:=range c.Themes {
			if !extensionName.MatchString(name)||!filepath.IsLocal(filepath.FromSlash(dir)){return fmt.Errorf("tema Bake inválido: %q",name)}
		}
		if c.Theme!=""&&c.Themes[c.Theme]==""{return fmt.Errorf("tema Bake desconhecido %q",c.Theme)}
		for _, dir := range []string{c.Commands, c.Templates} {
			if !filepath.IsLocal(filepath.FromSlash(dir)) {
				return fmt.Errorf("pasta fora do projeto: %q", dir)
			}
		}
		return nil
	}})
	return config.Load(layers...)
}

// TemplatesFor devolve os templates do projeto: os locais, se a pasta existir,
// sobre os embutidos.
func (c ProjectConfig) TemplatesFor(root string) Templates {
	dir := filepath.Join(root, filepath.FromSlash(c.Templates))
	t:=Templates{}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {t.Local=os.DirFS(dir)}
	if theme:=c.Themes[c.Theme];c.Theme!=""&&theme!="" {t.Theme=os.DirFS(filepath.Join(root,filepath.FromSlash(theme)))}
	return t
}

// ModulePath lê o caminho do módulo de um go.mod.
func ModulePath(goMod string) (string, error) {
	content, err := os.ReadFile(goMod)
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(content), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	return "", fmt.Errorf("module não encontrado em %s", goMod)
}

// Result descreve o que aconteceu com um arquivo.
type Result struct {
	Path   string
	Action string // criado, sobrescrito, atualizado, inalterado, mantido ou editado
}

// Writer grava os arquivos gerados sob Root, aplicando a política Existing.
type Writer struct {
	Root     string
	Existing Existing
}

// Write grava os arquivos e atualiza o manifesto. Caminhos absolutos ou que
// saem de Root são recusados antes de qualquer gravação.
func (w Writer) Write(files []File) ([]Result, error) {
	mode := w.Existing
	if mode == "" {
		mode = Skip
	}
	if !mode.valid() {
		return nil, fmt.Errorf("bake: política inválida %q", mode)
	}
	for _, f := range files {
		if !filepath.IsLocal(filepath.FromSlash(f.Path)) {
			return nil, fmt.Errorf("bake: caminho fora do projeto %q", f.Path)
		}
	}
	manifest, err := w.manifest()
	if err != nil {
		return nil, err
	}
	results := make([]Result, 0, len(files))
	for _, f := range files {
		target := filepath.Join(w.Root, filepath.FromSlash(f.Path))
		current, err := os.ReadFile(target)
		exists := err == nil
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return results, err
		}
		action := "criado"
		switch {
		case exists && bytes.Equal(current, f.Content):
			manifest[f.Path] = digest(f.Content)
			results = append(results, Result{f.Path, "inalterado"})
			continue
		case exists && mode == Force:
			action = "sobrescrito"
		case exists && mode == Update && manifest[f.Path] == digest(current):
			action = "atualizado"
		case exists && mode == Update:
			results = append(results, Result{f.Path, "editado"})
			continue
		case exists:
			results = append(results, Result{f.Path, "mantido"})
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return results, err
		}
		if err := os.WriteFile(target, f.Content, 0o644); err != nil {
			return results, err
		}
		manifest[f.Path] = digest(f.Content)
		results = append(results, Result{f.Path, action})
	}
	return results, w.saveManifest(manifest)
}

func digest(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func (w Writer) manifest() (map[string]string, error) {
	manifest := make(map[string]string)
	content, err := os.ReadFile(filepath.Join(w.Root, manifestFile))
	if errors.Is(err, fs.ErrNotExist) {
		return manifest, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(content, &manifest); err != nil {
		return nil, fmt.Errorf("bake: manifesto %s: %w", manifestFile, err)
	}
	return manifest, nil
}

func (w Writer) saveManifest(manifest map[string]string) error {
	content, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(w.Root, manifestFile)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, append(content, '\n'), 0o644)
}
