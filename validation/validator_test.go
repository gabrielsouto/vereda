package validation_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/validation"
)

func TestValidatorReuneErrosAninhadosESinalizaNomeDesconhecido(t *testing.T) {
	type address struct {
		City validation.Field[string] `json:"city"`
	}
	type input struct {
		Name    validation.Field[string]  `json:"name"`
		Address validation.Field[address] `json:"address"`
	}
	required := validation.FieldRules[string]{RequiredOnCreate: "Obrigatório"}
	addressValidator := validation.Validator[address]{
		validation.ForField("city", func(a address) validation.Field[string] { return a.City }, required),
	}
	sets := validation.Validators[input]{
		"create": {
			validation.ForField("name", func(in input) validation.Field[string] { return in.Name }, required),
			validation.Nested("address", func(in input) validation.Field[address] { return in.Address },
				validation.FieldRules[address]{TypeRule: "object", TypeMessage: "Informe um objeto"}, addressValidator),
		},
	}
	for _, tc := range []struct {
		body string
		want validation.Errors
	}{
		{`{"address":{}}`, validation.Errors{"name": {"_required": "Obrigatório"}, "address.city": {"_required": "Obrigatório"}}},
		{`{"address":[]}`, validation.Errors{"name": {"_required": "Obrigatório"}, "address": {"object": "Informe um objeto"}}},
		{`{"name":"Lia","address":null}`, nil},
	} {
		var in input
		if err := json.Unmarshal([]byte(tc.body), &in); err != nil {
			t.Fatal(err)
		}
		err := sets.Validate("create", in, validation.Create)
		var got validation.Errors
		if (err != nil && !errors.As(err, &got)) || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("validação de %s = %v, esperava %v", tc.body, err, tc.want)
		}
	}
	if err := sets.Validate("missing", input{}, validation.Create); !errors.Is(err, validation.ErrUnknownValidator) {
		t.Fatalf("conjunto desconhecido devolveu %v", err)
	}
}
