package orm

import (
	"slices"
	"testing"
	"time"
)

func TestTimestampRespeitaValorExplicito(t *testing.T) {
	agora := time.Date(2026, time.February, 2, 9, 0, 0, 0, time.FixedZone("teste", -3*3600))
	preservar := agora.Add(-time.Hour)
	b := Timestamp{Now: func() time.Time { return agora }}
	columns := []Column{{Name: "title", Value: "Título"}, {Name: "created", Value: preservar}}
	got := b.fill(columns, "created", "modified")
	want := []Column{columns[0], columns[1], {Name: "modified", Value: agora.UTC()}}
	if !slices.Equal(got, want) {
		t.Fatalf("colunas = %v, esperava %v", got, want)
	}
}
