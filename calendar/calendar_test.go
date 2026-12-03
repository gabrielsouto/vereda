package calendar

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestCalendarioFusoSemanaERecorrenciaMensal(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2024, 2, 28, 2, 30, 0, 0, time.UTC)
	cal := Calendar{Location: zone, Now: func() time.Time { return now }}
	if got := cal.LocalNow().Format(time.RFC3339); got != "2024-02-27T21:30:00-05:00" {
		t.Fatalf("relógio em Nova York = %q", got)
	}
	if got := cal.WeekStart(cal.LocalNow(), time.Monday).Format(time.DateOnly); got != "2024-02-26" {
		t.Fatalf("início da semana = %q", got)
	}
	next := cal.LocalNow()
	rule := Monthly{Day: 31, Hour: 9}
	for _, want := range []string{"2024-02-29T09:00:00-05:00", "2024-03-31T09:00:00-04:00", "2024-04-30T09:00:00-04:00"} {
		next, err = cal.NextMonthly(next, rule)
		if err != nil || next.Format(time.RFC3339) != want {
			t.Fatalf("próxima revisão = %s, %v, esperava %s", next, err, want)
		}
	}
	now = time.Date(2025, 3, 9, 0, 0, 0, 0, zone)
	next, err = cal.NextMonthly(cal.LocalNow(), Monthly{Day: 9, Hour: 2, Minute: 30})
	if err != nil || next.Format(time.RFC3339) != "2025-04-09T02:30:00-04:00" {
		t.Fatalf("horário inexistente na mudança de fuso: %s, %v", next, err)
	}
}
