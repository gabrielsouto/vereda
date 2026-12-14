package config

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// O mesmo arquivo pode ser lido pelo Loader instalado pelo composer.lock.
func TestDotenvComoCake(t *testing.T) {
	t.Setenv("VEREDA_ENV_PROCESS", "processo")
	for _, tc := range []struct {
		name, source string
		want         map[string]string
	}{
		{"comentários", "# início\r\n export VE_A = café # nota\rVE_B=a#b=c\nVE_C= # vazio\nVE_D=abc def", map[string]string{
			"VE_A": "café", "VE_B": "a#b=c", "VE_C": "", "VE_D": "abc def",
		}},
		{"aspas", `VE_A="um # dois" # nota
VE_B='a\tb\nc'
VE_C="um \"dois\""
VE_D='it\'s'
VE_E='001'`, map[string]string{
			"VE_A": "um # dois", "VE_B": "a\tb\nc", "VE_C": `um "dois"`, "VE_D": "it's", "VE_E": "001",
		}},
		{"escalares", "VE_A=TRUE\nVE_B=false\nVE_C=yes\nVE_D=No\nVE_E=null\nVE_F=003\nVE_G=3.50\nVE_H=\"false\"", map[string]string{
			"VE_A": "1", "VE_B": "", "VE_C": "1", "VE_D": "", "VE_E": "", "VE_F": "3", "VE_G": "3.5", "VE_H": "false",
		}},
		{"expansão", `VE_A=base
VE_B="${VE_A}/css"
VE_C='${VE_A}'
VE_D=$VE_A
VE_E=${VE_A}
VE_A=final
VEREDA_ENV_PROCESS=arquivo
VE_F=${VEREDA_ENV_PROCESS}`, map[string]string{
			"VE_A": "final", "VE_B": "base/css", "VE_C": "${VE_A}", "VE_D": "$VE_A", "VE_E": "base", "VEREDA_ENV_PROCESS": "processo", "VE_F": "arquivo",
		}},
		{"padrões", `VE_A=
VE_B=${VE_A:-reserva}
VE_C=${VE_A-reserva}
VE_D=${VE_F:=atribuído}
VE_E=${VE_F}
VE_G=${VE_H-padrão}`, map[string]string{
			"VE_A": "", "VE_B": "reserva", "VE_C": "", "VE_D": "atribuído", "VE_E": "atribuído", "VE_F": "atribuído", "VE_G": "padrão",
		}},
		{"booleanos", `VE_A=false
VE_B=true
VE_C="${VE_A} e ${VE_B}"
VE_D=${VE_B}
VE_E="${VE_A}"`, map[string]string{"VE_A": "", "VE_B": "1", "VE_C": "false e true", "VE_D": "1", "VE_E": "false"}},
		{"indefinida", "VE_A=${VE_AUSENTE}", nil},
		{"chave", "2VE_A=privado", nil},
		{"ponto", "VE.A=privado", nil},
		{"separador", "VE_A: privado", nil},
		{"aspas abertas", "VE_A=\"privado", nil},
		{"multilinha", "VE_A=\"privado\ntexto\"", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if php := os.Getenv("VEREDA_CAKE_PHP"); php != "" {
				path := filepath.Join(t.TempDir(), ".env")
				if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
					t.Fatal(err)
				}
				fixture, err := filepath.Abs("../reference/cake-standard/dotenv-fixture.php")
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.CommandContext(t.Context(), php, fixture, path)
				cmd.Dir = os.Getenv("VEREDA_CAKE_APP")
				data, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("Loader: %v, %s", err, data)
				}
				var cake map[string]string
				if err := json.Unmarshal(data, &cake); err != nil || (cake == nil) != (tc.want == nil) || !maps.Equal(cake, tc.want) {
					t.Fatalf("Cake: %s, esperado %v", data, tc.want)
				}
			}
			lookup, err := LocalEnv(fstest.MapFS{".env": {Data: []byte(tc.source)}}, ".env")
			if tc.want == nil {
				if err == nil || lookup != nil || strings.Contains(err.Error(), "privado") {
					t.Fatalf("erro: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for k, want := range tc.want {
				if got, ok := lookup(k); !ok || got != want {
					t.Errorf("%s = %q (%t), esperado %q", k, got, ok, want)
				}
			}
		})
	}
}
