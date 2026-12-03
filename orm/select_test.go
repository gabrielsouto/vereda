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
		Select[int](nil, "livro", nil, CastDecimal(column, 2, 3)),
	} {
		if statement, args, err := query.Build(); err == nil || statement != "" || args != nil {
			t.Fatalf("consulta inválida produziu %q com %v e erro %v", statement, args, err)
		}
	}
}

func TestSelectExpressoesVinculamValoresTipados(t *testing.T) {
	id, title, price := Col("livro.id"), Col("livro.titulo"), Col("livro.preco")
	const titleLiteral = "O'Hara_100%"
	query := Select[int](nil, "livro", nil, Sum(price), Avg(price), Min(price), Max(price)).
		Where(And(In(id, Values(int64(3), int64(7))...), Or(IsNull(price), And(
			Gt(price, Value(12.5)), Lte(price, Value(45.0)), Not(Like(title, Value("Rascunho%"))),
		)), Eq(title, Value(titleLiteral)), Ne(id, Value(int64(4))),
			Lt(id, Value(int64(10))), Gte(id, Value(int64(1)))))
	statement, args, err := query.Build()
	want := "SELECT SUM(livro.preco), AVG(livro.preco), MIN(livro.preco), MAX(livro.preco) FROM livro" +
		" WHERE (livro.id IN (@qb0, @qb1) AND (livro.preco IS NULL OR (livro.preco > @qb2 AND livro.preco <= @qb3" +
		" AND NOT (livro.titulo LIKE @qb4))) AND livro.titulo = @qb5 AND livro.id <> @qb6 AND livro.id < @qb7 AND livro.id >= @qb8)"
	if err != nil || statement != want {
		t.Fatalf("SQL = %q, %v", statement, err)
	}
	values := []any{int64(3), int64(7), 12.5, 45.0, "Rascunho%", titleLiteral, int64(4), int64(10), int64(1)}
	_, positionalArgs, err := rebind(statement, args)
	if err != nil || !reflect.DeepEqual(positionalArgs, values) {
		t.Fatalf("parâmetros posicionais = %#v, %v", positionalArgs, err)
	}
	empty, args, err := Select[int](nil, "livro", nil, id).
		Where(Not(In(id, Values[int64]()...)), Eq(title, Value(titleLiteral))).Build()
	if empty != "SELECT livro.id FROM livro WHERE NOT (1 = 0) AND livro.titulo = @qb0" || err != nil ||
		!reflect.DeepEqual(args, []any{sql.Named("qb0", titleLiteral)}) {
		t.Fatalf("lista vazia: %q, %#v, %v", empty, args, err)
	}
}
