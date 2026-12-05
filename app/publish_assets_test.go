package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestPublicacaoSeletivaDeAssets(t *testing.T) {
	webroot, source := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "logo.txt"), []byte("logo"), 0o600); err != nil {
		t.Fatal(err)
	}
	core := Plugin{Name: "Core", Assets: fstest.MapFS{"nested/style.css": {Data: []byte("body {}")}}}
	reports := Plugin{Name: "Reports", AssetDirectory: source}
	for _, plugin := range []Plugin{core, reports} {
		method, err := PublishAssets(t.Context(), webroot, plugin, plugin.Name == "Reports")
		if err != nil || (method != "copy" && method != "symlink") {
			t.Fatalf("%s: publicação %q, erro %v", plugin.Name, method, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(webroot, "plugins", "reports", "logo.txt")); err != nil || string(data) != "logo" {
		t.Fatalf("publicação: %q, %v", data, err)
	}
	if err := RemovePublishedAssets(t.Context(), webroot, reports); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(webroot, "plugins", "reports")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("publicação restante: %v", err)
	}
	if _, err := os.Stat(filepath.Join(webroot, "plugins", "core", "nested", "style.css")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(source, "logo.txt")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(webroot, "plugins", "manual")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RemovePublishedAssets(t.Context(), webroot, Plugin{Name: "Manual"}); err == nil {
		t.Fatal("remoção aceitou diretório criado manualmente")
	}
}
