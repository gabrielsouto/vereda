package orm

import (
	"database/sql"
	"reflect"
	"testing"
)

func TestSelectCompilaCondicoesEParametrosNaOrdemSQL(t *testing.T) {
	id, livro := Col("editora.id"), Col("livro.id")
	base := Select[int](nil, "editora", nil, id, Count(livro).As("total")).
		LeftJoin("livro", And(Eq(Col("livro.editora_id"), id), Eq(Col("livro.ano"), Value("2020")))).
		GroupBy(id)
	filter := base.Where(Or(Eq(id, Value(1)), Eq(id, Value(2)))).
		Having(Eq(Count(livro), Value(4))).
		OrderBy(id, true)

	statement, args, err := filter.Build()
	want := "SELECT editora.id, COUNT(livro.id) AS total FROM editora" +
		" LEFT JOIN livro ON (livro.editora_id = editora.id AND livro.ano = @qb0)" +
		" WHERE (editora.id = @qb1 OR editora.id = @qb2)" +
		" GROUP BY editora.id HAVING COUNT(livro.id) = @qb3 ORDER BY editora.id DESC"
	if err != nil || statement != want {
		t.Fatalf("SQL = %q, %v", statement, err)
	}
	wantArgs := []any{sql.Named("qb0", "2020"), sql.Named("qb1", 1), sql.Named("qb2", 2), sql.Named("qb3", 4)}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("argumentos = %#v", args)
	}
	_, positionalArgs, err := rebind(statement, args)
	if err != nil || !reflect.DeepEqual(positionalArgs, []any{"2020", 1, 2, 4}) {
		t.Fatalf("parâmetros posicionais = %#v, %v", positionalArgs, err)
	}
	sibling := base.Where(Eq(id, Value(3)))
	if _, got, err := sibling.Build(); err != nil || !reflect.DeepEqual(got, []any{sql.Named("qb0", "2020"), sql.Named("qb1", 3)}) {
		t.Fatalf("a consulta derivada contaminou a consulta de origem: %#v, %v", got, err)
	}
}

func TestSelectRejeitaClausulasInvalidas(t *testing.T) {
	column := Col("livro.id")
	base := Select[int](nil, "livro", nil, column)
	for _, query := range []SelectQuery[int]{
		Select[int](nil, "livro", nil),
		Select[int](nil, "livro", nil, Col("livro..id")),
		Select[int](nil, "livro", nil, column.As("livro.id")),
		base.InnerJoin("outra tabela", Eq(column, Value(1))),
		base.LeftJoin("editora", Predicate{}),
		base.Where(Or()),
	} {
		if statement, args, err := query.Build(); err == nil || statement != "" || args != nil {
			t.Fatalf("consulta inválida produziu %q com %v e erro %v", statement, args, err)
		}
	}
}
