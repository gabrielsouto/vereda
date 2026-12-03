// Package calendar faz cálculos de calendário com fuso e relógio explícitos.
package calendar

import (
	"errors"
	"time"
)

// Calendar usa UTC por padrão e recebe um relógio substituível.
type Calendar struct {
	Location *time.Location
	Now      func() time.Time
}

func (c Calendar) location() *time.Location {
	if c.Location == nil {
		return time.UTC
	}
	return c.Location
}

func (c Calendar) LocalNow() time.Time {
	now := c.Now
	if now == nil {
		now = time.Now
	}
	return now().In(c.location())
}

// WeekStart retorna a data civil do início da semana em UTC, sem horário local.
func (c Calendar) WeekStart(value time.Time, first time.Weekday) time.Time {
	y, m, d := value.In(c.location()).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	offset := (int(day.Weekday()) - int(first) + 7) % 7
	return day.AddDate(0, 0, -offset)
}

// Monthly agenda um horário local, ajustando dias 29 a 31 ao último dia
// de meses mais curtos. Se o horário local não existir, pula aquele mês.
type Monthly struct {
	Day    int
	Hour   int
	Minute int
}

func (c Calendar) NextMonthly(after time.Time, rule Monthly) (time.Time, error) {
	if rule.Day < 1 || rule.Day > 31 || rule.Hour < 0 || rule.Hour > 23 || rule.Minute < 0 || rule.Minute > 59 {
		return time.Time{}, errors.New("calendar: recorrência mensal inválida")
	}
	loc := c.location()
	year, month, _ := after.In(loc).Date()
	for {
		last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
		day := min(rule.Day, last)
		next := time.Date(year, month, day, rule.Hour, rule.Minute, 0, 0, loc)
		if next.Day() == day && next.Hour() == rule.Hour && next.Minute() == rule.Minute && next.After(after) {
			return next, nil
		}
		year, month, _ = time.Date(year, month+1, 1, 0, 0, 0, 0, time.UTC).Date()
	}
}
