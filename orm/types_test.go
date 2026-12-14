package orm

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDecimalExato(t *testing.T) {
	for _, tc := range []struct {
		in, want         string
		precision, scale int
	}{
		{"99999999999999.1234", "99999999999999.1234", 18, 4},
		{"-000.00", "0.0000", 4, 4},
		{"-001.1", "-1.1000", 5, 4},
		{"0.1", "0.10", 2, 2},
		{"42", "42", 2, 0},
		{"1.00001", "", 18, 4},
		{"1.0", "", 2, 2},
		{"1e2", "", 18, 4},
	} {
		got, err := ParseDecimal(tc.in, tc.precision, tc.scale)
		if string(got) != tc.want || (err == nil) != (tc.want != "") {
			t.Fatalf("decimal %q: %q, %v", tc.in, got, err)
		}
	}
	var d Decimal
	if err := d.Scan([]byte("120.0100")); err != nil || d != "120.0100" {
		t.Fatalf("Scan decimal = %q, %v", d, err)
	}
	if err := d.Scan(0.001); err == nil {
		t.Fatal("float foi aceito como decimal exato")
	}
}

func TestDateCivil(t *testing.T) {
	var d Date
	moment := time.Date(2024, 2, 29, 23, 30, 0, 0, time.FixedZone("local", -3*3600))
	if err := d.Scan(moment); d != "2024-02-29" || err != nil {
		t.Fatalf("data civil = %q, %v", d, err)
	}
	if _, err := ParseDate("2025-02-29"); err == nil {
		t.Fatal("data inválida aceita")
	}
	if _, err := Date("2025-1-01").Value(); err == nil {
		t.Fatal("formato fora do contrato foi aceito")
	}
}

func TestUUIDText(t *testing.T) {
	const input = "A0B1C2D3-4567-489A-8BCD-0123456789AB"
	const want = "a0b1c2d3-4567-489a-8bcd-0123456789ab"
	var u UUID
	if err := u.Scan([]byte(input)); err != nil || string(u) != want {
		t.Fatalf("UUID: %q (%v)", u, err)
	}
	if got, err := u.Value(); err != nil || got != want {
		t.Fatalf("Value: %v (%v)", got, err)
	}
	for _, invalid := range []any{nil, "a0b1", 42, make([]byte, 16)} {
		if err := u.Scan(invalid); err == nil || string(u) != want {
			t.Fatalf("Scan inválido alterou UUID: %v -> %q (%v)", invalid, u, err)
		}
	}
	if _, err := UUID("bad").Value(); err == nil {
		t.Fatal("UUID inválido aceito")
	}
}

func TestJSONValue(t *testing.T) {
	input := []byte("{\"n\":9007199254740993}")
	var j JSONValue
	if err := j.Scan(input); err != nil {
		t.Fatal(err)
	}
	input[0] = '['
	if got, err := j.Value(); err != nil || got != "{\"n\":9007199254740993}" {
		t.Fatalf("Value: %v (%v)", got, err)
	}
	encoded, err := json.Marshal(j)
	if err != nil || string(encoded) != "{\"n\":9007199254740993}" {
		t.Fatalf("Marshal: %s (%v)", encoded, err)
	}
	if err := j.Scan("invalid"); err == nil || string(j) != string(encoded) {
		t.Fatal("Scan inválido não preservou valor")
	}
	if err := json.Unmarshal([]byte("null"), &j); err != nil {
		t.Fatal(err)
	}
	if got, err := j.Value(); err != nil || got != "null" {
		t.Fatalf("JSON null: %v (%v)", got, err)
	}
	if err := j.Scan(nil); err != nil {
		t.Fatal(err)
	}
	if got, err := j.Value(); err != nil || got != nil {
		t.Fatalf("SQL NULL: %v (%v)", got, err)
	}
	if _, err := JSONValue("invalid").Value(); err == nil {
		t.Fatal("JSON inválido aceito")
	}
}
