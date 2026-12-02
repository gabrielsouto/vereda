package orm

import (
	"slices"
	"time"
)

// Timestamp preenche created na criação e modified em cada gravação.
// O relógio padrão usa UTC com precisão de segundos. Now permite usar outro
// relógio, por exemplo para reproduzir os instantes em um teste.
type Timestamp struct {
	Now func() time.Time
}

func (b Timestamp) now() time.Time {
	if b.Now != nil {
		return b.Now().UTC()
	}
	return time.Now().UTC().Truncate(time.Second)
}

// Modified produz a coluna de auditoria para uma mudança feita só em relações.
// A aplicação a passa a UpdateByID na mesma transação que grava os vínculos.
func (b Timestamp) Modified() Column {
	return Column{Name: "modified", Value: b.now()}
}

func (b Timestamp) fill(columns []Column, names ...string) []Column {
	var missing []string
	for _, name := range names {
		if !slices.ContainsFunc(columns, func(col Column) bool { return col.Name == name }) {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return columns
	}
	at := b.now()
	result := slices.Clone(columns)
	for _, name := range missing {
		result = append(result, Column{Name: name, Value: at})
	}
	return result
}
