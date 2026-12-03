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

func TestTimestampConfiguraEventos(t *testing.T) {
	at := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	b := Timestamp{Now: func() time.Time { return at }, Events: map[TimestampEvent][]string{
		TimestampCreate: {"recorded_at", "revised_at"},
		TimestampUpdate: {"revised_at"},
		"review":        {"reviewed_at"},
		"bad":           {"revised_at", "REVISED_AT"},
	}}
	for event, expected := range map[TimestampEvent][]Column{
		TimestampCreate: {{"recorded_at", at}, {"revised_at", at}},
		TimestampUpdate: {{"revised_at", at}},
		"review":        {{"reviewed_at", at}},
		"unused":        nil,
	} {
		got, err := b.Apply(event)
		if err != nil || !slices.Equal(got, expected) {
			t.Fatalf("%s = %#v, %v", event, got, err)
		}
	}
	if _, err := b.Apply("bad"); err == nil {
		t.Fatal("evento com colunas duplicadas foi aceito")
	}
}
