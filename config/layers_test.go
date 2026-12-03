package config

import (
	"errors"
	"io/fs"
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
