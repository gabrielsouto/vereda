package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// PluginSettings habilita o plugin e restringe os ambientes em que ele roda.
// O valor padrão de Environment ou EntryPoint é "all".
type PluginSettings struct {
	Enabled     bool   `json:"enabled"`
	Environment string `json:"environment,omitempty"`
	EntryPoint  string `json:"entry_point,omitempty"`
	Optional bool `json:"optional,omitempty"`
	NoBootstrap bool `json:"no_bootstrap,omitempty"`
	NoConsole bool `json:"no_console,omitempty"`
	NoMiddleware bool `json:"no_middleware,omitempty"`
	NoRoutes bool `json:"no_routes,omitempty"`
	NoServices bool `json:"no_services,omitempty"`
	NoEvents bool `json:"no_events,omitempty"`
}

// PluginConfig guarda a ativação persistente de cada plugin compilado.
type PluginConfig map[string]PluginSettings

// ReadPlugins lê a configuração compartilhada entre servidor e console.
func ReadPlugins(source fs.FS, name string) (PluginConfig, error) {
	data, err := fs.ReadFile(source, name)
	if errors.Is(err, fs.ErrNotExist) {
		return make(PluginConfig), nil
	}
	if err != nil {
		return nil, err
	}
	cfg := make(PluginConfig)
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("app: ler plugins: %w", err)
	}
	if cfg == nil {
		return nil, fmt.Errorf("app: a configuração de plugins precisa ser um objeto JSON")
	}
	return cfg, nil
}

// WritePlugins substitui o arquivo completo após gravar a nova configuração.
func WritePlugins(name string, cfg PluginConfig) error {
	if cfg == nil {
		cfg = make(PluginConfig)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".vereda-plugins-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}

// SelectPlugins seleciona os plugins compilados habilitados para a execução.
// As dependências também precisam estar habilitadas no ambiente escolhido.
func SelectPlugins(available []Plugin, config PluginConfig, debug, cli bool) ([]Plugin, error) {
	known := make(map[string]bool, len(available))
	var selected []Plugin
	for _, plugin := range available {
		if known[plugin.Name] {
			return nil, fmt.Errorf("%w: %q", ErrDuplicatePlugin, plugin.Name)
		}
		known[plugin.Name] = true
		cfg := config[plugin.Name]
		if cfg.Enabled && cfg.matches(debug, cli) {
			if cfg.NoBootstrap { plugin.Bootstrap=nil }
			if cfg.NoBootstrap || cfg.NoEvents { plugin.Events=nil }
			if cfg.NoServices { plugin.Services=nil }
			if cfg.NoConsole { plugin.Commands=nil }
			if cfg.NoMiddleware { plugin.Middleware=nil }
			if cfg.NoRoutes { plugin.Routes=nil;plugin.ScopedRoutes=nil }
			selected = append(selected, plugin)
		}
	}
	for name, cfg := range config {
		if !known[name] && !cfg.Optional {
			return nil, fmt.Errorf("app: plugin %q não está registrado na aplicação", name)
		}
		switch cfg.Environment {
		case "", "all", "development", "production":
		default:
			return nil, fmt.Errorf("app: ambiente inválido para o plugin %q: %q", name, cfg.Environment)
		}
		switch cfg.EntryPoint {
		case "", "all", "web", "cli":
		default:
			return nil, fmt.Errorf("app: entrada inválida para o plugin %q: %q", name, cfg.EntryPoint)
		}
	}
	return orderPlugins(selected)
}

func (c PluginSettings) matches(debug, cli bool) bool {
	if c.Environment == "development" && !debug || c.Environment == "production" && debug {
		return false
	}
	return !(c.EntryPoint == "web" && cli || c.EntryPoint == "cli" && !cli)
}
