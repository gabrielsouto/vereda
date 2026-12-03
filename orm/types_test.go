package orm

import (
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
