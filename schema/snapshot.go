package schema

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/gabrielsouto/vereda/migrate"
)

// Snapshot lê as tabelas selecionadas do catálogo. Sem seleção, lê as tabelas
// da aplicação em ordem de nome e ignora o histórico interno de migrations.
func Snapshot(ctx context.Context, db Queryer, d migrate.Dialect, names ...string) ([]Table, error) {
	if len(names) == 0 {
		var err error
		names, err = Tables(ctx, db, d)
		if err != nil {
			return nil, err
		}
		names = slices.DeleteFunc(names, func(name string) bool { return name == "vereda_schema_versions" })
	} else {
		names = slices.Clone(names)
		slices.Sort(names)
		names = slices.Compact(names)
	}
	tables := make([]Table, 0, len(names))
	for _, name := range names {
		table, err := Inspect(ctx, db, d, name)
		if err != nil {
			return nil, err
		}
		tables = append(tables, table)
	}
	return tables, nil
}

// Diff produz operações reproduzíveis de before para after. Mudanças de nome
// precisam ser declaradas com RenameTable ou RenameColumn, pois dois schemas
// não indicam se uma remoção e uma adição são a mesma estrutura renomeada.
func Diff(before, after []Table) ([]Operation, error) {
	oldTables, err := tableMap(before)
	if err != nil {
		return nil, err
	}
	newTables, err := tableMap(after)
	if err != nil {
		return nil, err
	}
	removed, err := dependencyOrder(oldTables, newTables)
	if err != nil {
		return nil, err
	}
	created, err := dependencyOrder(newTables, oldTables)
	if err != nil {
		return nil, err
	}

	var dropKeys, dropIndexes, columns, addIndexes, addKeys []Operation
	for _, name := range slices.Sorted(maps.Keys(newTables)) {
		oldTable, exists := oldTables[name]
		if !exists {
			continue
		}
		newTable := newTables[name]
		if !slices.Equal(oldTable.PrimaryKey, newTable.PrimaryKey) {
			return nil, fmt.Errorf("schema: Diff não altera a chave primária de %s", name)
		}
		keys := changed(oldTable.ForeignKeys, newTable.ForeignKeys, func(key ForeignKey) string { return key.Name })
		for _, key := range keys {
			dropKeys = append(dropKeys, DropForeignKey(name, key))
		}
		indexes := changed(oldTable.Indexes, newTable.Indexes, func(index Index) string { return index.Name })
		for _, index := range indexes {
			dropIndexes = append(dropIndexes, DropIndex(name, index))
		}
		nextColumns, err := diffColumns(oldTable, newTable)
		if err != nil {
			return nil, err
		}
		columns = append(columns, nextColumns...)
		indexes = changed(newTable.Indexes, oldTable.Indexes, func(index Index) string { return index.Name })
		for _, index := range indexes {
			addIndexes = append(addIndexes, AddIndex(name, index))
		}
		keys = changed(newTable.ForeignKeys, oldTable.ForeignKeys, func(key ForeignKey) string { return key.Name })
		for _, key := range keys {
			addKeys = append(addKeys, AddForeignKey(name, key))
		}
	}
	ops := append(dropKeys, dropIndexes...)
	for _, table := range slices.Backward(removed) {
		ops = append(ops, DropTable(table))
	}
	ops = append(ops, columns...)
	ops = append(ops, addIndexes...)
	for _, table := range created {
		ops = append(ops, CreateTable(table))
	}
	return append(ops, addKeys...), nil
}

func tableMap(tables []Table) (map[string]Table, error) {
	byName := make(map[string]Table, len(tables))
	for _, table := range tables {
		if err := table.validate(); err != nil {
			return nil, err
		}
		if _, exists := byName[table.Name]; exists {
			return nil, fmt.Errorf("schema: tabela repetida %q", table.Name)
		}
		// ON UPDATE omitido e NO ACTION explícito têm o mesmo efeito.
		// Clone para não modificar a definição fornecida pelo chamador.
		table.ForeignKeys = slices.Clone(table.ForeignKeys)
		for i := range table.ForeignKeys {
			table.ForeignKeys[i].OnUpdate = updateAction(table.ForeignKeys[i].OnUpdate)
		}
		byName[table.Name] = table
	}
	return byName, nil
}

// dependencyOrder ordena as tabelas exclusivas pelo destino de suas chaves.
func dependencyOrder(tables, shared map[string]Table) ([]Table, error) {
	pending := make(map[string]Table)
	for name, table := range tables {
		if _, exists := shared[name]; !exists {
			pending[name] = table
		}
	}
	var order []Table
	for len(pending) > 0 {
		before := len(pending)
		for _, name := range slices.Sorted(maps.Keys(pending)) {
			table := pending[name]
			if slices.ContainsFunc(table.ForeignKeys, func(key ForeignKey) bool {
				_, waits := pending[key.References]
				return waits && key.References != name
			}) {
				continue
			}
			order = append(order, table)
			delete(pending, name)
		}
		if len(pending) == before {
			return nil, fmt.Errorf("schema: ciclo entre tabelas %v, declare as chaves separadamente", slices.Sorted(maps.Keys(pending)))
		}
	}
	return order, nil
}

func changed[T any](source, target []T, name func(T) string) []T {
	targets := make(map[string]T, len(target))
	for _, item := range target {
		targets[name(item)] = item
	}
	var out []T
	for _, item := range source {
		other, exists := targets[name(item)]
		if !exists || !reflect.DeepEqual(item, other) {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b T) int { return cmp.Compare(name(a), name(b)) })
	return out
}

func diffColumns(before, after Table) ([]Operation, error) {
	oldColumns := make(map[string]Column, len(before.Columns))
	newColumns := make(map[string]Column, len(after.Columns))
	for _, c := range before.Columns {
		oldColumns[c.Name] = c
	}
	for _, c := range after.Columns {
		newColumns[c.Name] = c
	}
	var ops []Operation
	for _, c := range before.Columns {
		if _, exists := newColumns[c.Name]; !exists {
			ops = append(ops, DropColumn(before.Name, c))
		}
	}
	for _, c := range after.Columns {
		old, exists := oldColumns[c.Name]
		switch {
		case !exists:
			ops = append(ops, AddColumn(after.Name, c))
		case old.Identity != c.Identity:
			return nil, fmt.Errorf("schema: Diff não altera a identidade de %s.%s", after.Name, c.Name)
		case old != c:
			ops = append(ops, ChangeColumn(after.Name, old, c))
		}
	}
	return ops, nil
}
