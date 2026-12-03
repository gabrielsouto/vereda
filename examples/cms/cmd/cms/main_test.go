package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/console"
)

func TestComandosDeCatalogoSQLite(t *testing.T) {
	t.Setenv("CMS_SQLSERVER_DSN", "")
	t.Setenv("CMS_MYSQL_DSN", "")
	program, err := newProgram()
	if err != nil {
		t.Fatal(err)
	}
	want := []summary{{10, "Primeira pauta"}, {30, "Notas de campo"}}
	for _, tc := range []struct {
		args  []string
		stdin string
	}{
		{[]string{"catalog", "list", "lia", "--format", "json"}, ""},
		{[]string{"catalog", "preview", "lia", "--format", "json"}, ""},
		{[]string{"catalog", "preview", "--format", "json"}, "lia\n"},
	} {
		var out, errors bytes.Buffer
		code := program.Execute(t.Context(), tc.args, console.Streams{In: strings.NewReader(tc.stdin), Out: &out, Err: &errors})
		var got []summary
		output := out.String()
		if tc.stdin != "" {
			if !strings.HasPrefix(output, "Autor (all, lia, rui): ") {
				t.Fatalf("pergunta ausente em %q", output)
			}
			output = strings.TrimPrefix(output, "Autor (all, lia, rui): ")
		}
		err := json.Unmarshal([]byte(output), &got)
		if code != console.ExitOK || err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%v: código %d, saída %q, erro %q, decode %v", tc.args, code, out.String(), errors.String(), err)
		}
	}
}
