package orm

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

type TimestampEvent string

const (
	TimestampCreate TimestampEvent = "create"
	TimestampUpdate TimestampEvent = "update"
)

// Timestamp pode preencher colunas por evento. Por padrão preenche created
// na criação e modified em cada gravação.
// O relógio padrão usa UTC com precisão de segundos. Now permite usar outro
// relógio, por exemplo para reproduzir os instantes em um teste.
type Timestamp struct {
	Now func() time.Time
	// Events mapeia eventos para colunas. nil mantém created e modified.
	// Para gravar um evento explícito, use Table.TouchByKey.
	Events map[TimestampEvent][]string
}

func (b Timestamp) fields(event TimestampEvent) []string {
	if b.Events != nil {
		return b.Events[event]
	}
	switch event {
	case TimestampCreate:
		return []string{"created", "modified"}
	case TimestampUpdate:
		return []string{"modified"}
	default:
		return nil
	}
}

// Apply preenche as colunas do evento que ainda não foram informadas.
// Todas as colunas preenchidas na mesma chamada recebem o mesmo instante.
func (b Timestamp) Apply(event TimestampEvent, columns ...Column) ([]Column, error) {
	fields := b.fields(event)
	if err := validateColumnNames(fields); err != nil {
		return nil, err
	}
	return b.fill(columns, fields...), nil
}

// TouchByKey grava somente as datas configuradas para o evento solicitado.
func (t Table[T]) TouchByKey(ctx context.Context, key Key, event TimestampEvent) (int64, error) {
	if t.Timestamp == nil || len(t.Timestamp.fields(event)) == 0 {
		return 0, fmt.Errorf("orm: evento de Timestamp sem campos %q", event)
	}
	where, err := t.keyPredicate(key)
	if err != nil {
		return 0, err
	}
	columns, err := t.Timestamp.Apply(event)
	if err != nil {
		return 0, err
	}
	return t.UpdateAll(ctx, where, columns...)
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
		if !slices.ContainsFunc(columns, func(col Column) bool { return strings.EqualFold(col.Name, name) }) {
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

// TouchAll applies a configured timestamp event to an explicit predicate,
// with a single clock sample for the entire update.
func(t Table[T])TouchAll(ctx context.Context,where Predicate,event TimestampEvent)(int64,error){
 if t.Timestamp==nil||len(t.Timestamp.fields(event))==0{return 0,fmt.Errorf("orm: evento de Timestamp sem campos %q",event)}
 columns,err:=t.Timestamp.Apply(event)
 if err!=nil{return 0,err}
 return t.UpdateAll(ctx,where,columns...)
}
