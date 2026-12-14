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
	return diffForDialect("", before, after)
}

// DiffForDialect planeja mudanças considerando as limitações do banco.
// No SQLite, alterações de tipo, nulabilidade e chaves estrangeiras exigem
// recriação explícita da tabela. Separe criação/remoção de outras tabelas
// das recriações e forneça as definições completas de origem e destino.
func DiffForDialect(d migrate.Dialect, before, after []Table) ([]Operation, error) {
	if err := supported(d); err != nil {
		return nil, err
	}
	return diffForDialect(d, before, after)
}

func diffForDialect(d migrate.Dialect, before, after []Table) ([]Operation, error) {
	oldTables, err := tableMap(before)
	if err != nil {
		return nil, err
	}
	newTables, err := tableMap(after)
	if err != nil {
		return nil, err
	}
	// Normalize effective temporal defaults without mutating caller snapshots.
	// Diff without a dialect retains explicit declarations.
	if d!="" {
		for _,tables:=range []map[string]Table{oldTables,newTables}{
			for name,table:=range tables{
				table.Columns=slices.Clone(table.Columns)
				for i,col:=range table.Columns{
					if err:=validateColumnDialect(d,col);err!=nil{return nil,err}
					if col.Type==DateTime||col.Type==DateTimeTZ{
						col.TimePrecision=catalogTemporalPrecision(d,col.Type,temporalDigits(d,col))
					}
					table.Columns[i]=col
				}
				tables[name]=table
			}
		}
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
		if d == migrate.SQLite && sqliteNeedsRebuild(oldTable, newTable) {
			if len(created) != 0 || len(removed) != 0 {
				return nil, fmt.Errorf("schema: separe a recriação SQLite de %s da criação/remoção de outras tabelas", name)
			}
			for _, tables := range []map[string]Table{oldTables, newTables} {
				for _, table := range tables {
					for _, fk := range table.ForeignKeys {
						if fk.References == name {
							return nil, fmt.Errorf("schema: recriação SQLite de %s tem referência de %s", name, table.Name)
						}
					}
				}
			}
			op := RebuildSQLiteTable(oldTable, newTable)
			if _, err := op.up(d); err != nil {
				return nil, err
			}
			if _, err := op.down(d); err != nil {
				return nil, err
			}
			columns = append(columns, op)
			continue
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

func sqliteNeedsRebuild(before, after Table) bool {
	keyName := func(key ForeignKey) string { return key.Name }
	if len(changed(before.ForeignKeys, after.ForeignKeys, keyName)) > 0 ||
		len(changed(after.ForeignKeys, before.ForeignKeys, keyName)) > 0 {
		return true
	}
	old := make(map[string]Column, len(before.Columns))
	for _, c := range before.Columns {
		old[c.Name] = c
	}
	for _, c := range after.Columns {
		if previous, ok := old[c.Name]; ok && previous != c {
			return true
		}
	}
	return false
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
