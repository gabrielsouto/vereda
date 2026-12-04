package config

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

type testConfig struct {
	Label    string `json:"label"`
	Attempts int    `json:"attempts"`
}

func TestConfiguracaoEmCamadas(t *testing.T) {
	files := fstest.MapFS{
		"default.json": {Data: []byte(`{"label":"plugin","attempts":2}`)},
		"app.json":     {Data: []byte(`{"label":"app"}`)},
	}
	environment := Layer[testConfig]{Name: "ambiente", Apply: func(c *testConfig) error {
		if c.Label != "app" {
			t.Errorf("camada da aplicação chegou como %q", c.Label)
		}
		c.Label = "ambiente"
		return nil
	}}
	got, err := Load(JSON[testConfig](files, "default.json"), JSON[testConfig](files, "app.json"), environment)
	if err != nil || got != (testConfig{"ambiente", 2}) {
		t.Fatalf("configuração = %+v, %v", got, err)
	}
}

func TestConfiguracaoRejeitaDocumentoInvalido(t *testing.T) {
	for _, body := range []string{
		`{"label":"x","typo":true}`, `{"attempts":"2"}`, `{"label":"x"} {}`, `null`, `[]`, `{`,
	} {
		files := fstest.MapFS{"bad.json": {Data: []byte(body)}}
		got, err := Load(JSON[testConfig](files, "bad.json"))
		if got != (testConfig{}) || err == nil || !strings.Contains(err.Error(), "bad.json") {
			t.Errorf("%q: configuração = %+v, %v", body, got, err)
		}
	}
	if _, err := Load(JSON[testConfig](fstest.MapFS{}, "missing.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("arquivo ausente = %v", err)
	}
}

func TestDotenvLocalSemAlterarProcesso(t *testing.T) {
	const key = "VEREDA_TEST_DOTENV_ONLY"
	t.Setenv(key, "temporário")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VEREDA_TEST_DOTENV_PROCESS", "processo")
	files := fstest.MapFS{".env": {Data: []byte("# teste\n" + key + "=\"valor local\"\nVEREDA_TEST_DOTENV_PROCESS=arquivo\n")}}
	lookup, err := LocalEnv(files, ".env")
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := lookup(key); !ok || value != "valor local" {
		t.Fatalf("valor do arquivo: %q (%t)", value, ok)
	}
	if value, _ := lookup("VEREDA_TEST_DOTENV_PROCESS"); value != "processo" {
		t.Fatalf("valor do processo: %q", value)
	}
	if _, ok := os.LookupEnv(key); ok {
		t.Fatal("o arquivo alterou o ambiente do processo")
	}
	if _, err := LocalEnv(files, "ausente"); err != nil {
		t.Fatal(err)
	}
	files[".env"].Data = []byte(key + "=\"valor privado sem fechar")
	if _, err := LocalEnv(files, ".env"); err == nil || strings.Contains(err.Error(), "valor privado") {
		t.Fatalf("erro de arquivo inválido: %v", err)
	}
}
