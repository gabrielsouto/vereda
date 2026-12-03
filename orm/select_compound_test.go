package orm

import (
	"database/sql"
	"reflect"
	"testing"
)

func TestSelectCompostoMantemOrdemDosParametros(t *testing.T) {
	pedido := Select[int](nil, "pedido", nil, Col("cliente_id")).Where(Gte(Col("id"), Value(int64(9))))
	devolucao := Select[int](nil, "devolucao", nil, Col("cliente_id")).Distinct().Where(Gt(Col("quantidade"), Value(int64(2))))
	cliente := Select[int](nil, "cliente", nil, Col("id")).Where(Like(Col("nome"), Value("Cliente%")))
	total := Select[int](nil, "devolucao", nil, Sum(Col("quantidade"))).Where(Eq(Col("status"), Value("aceita")))
	query := SelectFrom[any](nil, pedido.UnionAll(devolucao), "mov", nil, Col("mov.cliente_id"), Scalar(total).As("total")).
		Where(Exists(cliente)).OrderBy(Col("mov.cliente_id"), false)
	sqlText, args, err := query.Build()
	want := "SELECT mov.cliente_id, (SELECT SUM(quantidade) FROM devolucao WHERE status = @qb0) AS total" +
		" FROM (SELECT cliente_id FROM pedido WHERE id >= @qb1 UNION ALL SELECT DISTINCT cliente_id FROM devolucao WHERE quantidade > @qb2) AS mov" +
		" WHERE EXISTS (SELECT id FROM cliente WHERE nome LIKE @qb3) ORDER BY mov.cliente_id ASC"
	if sqlText != want || err != nil || !reflect.DeepEqual(args, []any{sql.Named("qb0", "aceita"), sql.Named("qb1", int64(9)),
		sql.Named("qb2", int64(2)), sql.Named("qb3", "Cliente%")}) {
		t.Fatalf("SQL composto = %q, %#v, %v", sqlText, args, err)
	}
	_, positionalArgs, err := rebind(sqlText, args)
	if err != nil || !reflect.DeepEqual(positionalArgs, []any{"aceita", int64(9), int64(2), "Cliente%"}) {
		t.Fatalf("parâmetros posicionais = %#v, %v", positionalArgs, err)
	}
	nested, _, err := pedido.Union(devolucao.UnionAll(pedido)).Build()
	if err != nil || nested != "SELECT cliente_id FROM pedido WHERE id >= @qb0 UNION "+
		"SELECT * FROM (SELECT DISTINCT cliente_id FROM devolucao WHERE quantidade > @qb1 UNION ALL SELECT cliente_id FROM pedido WHERE id >= @qb2) AS vereda_union" {
		t.Fatalf("união aninhada = %q, %v", nested, err)
	}
}

func TestSelectCompostoRejeitaProjecoesEOrdemIncompativeis(t *testing.T) {
	id := Col("id")
	base := Select[int](nil, "pedido", nil, id)
	duas := Select[int](nil, "devolucao", nil, id, Col("pedido_id"))
	for _, query := range []SelectQuery[int]{
		base.Union(duas), base.UnionAll(nil),
		base.Union(base.OrderBy(id, false)),
		Select[int](nil, "pedido", nil, Scalar(duas)),
		SelectFrom[int](nil, base, "mov.invalido", nil, id),
		base.Where(Exists(base.OrderBy(id, false))),
	} {
		if statement, args, err := query.Build(); err == nil || statement != "" || args != nil {
			t.Fatalf("consulta inválida produziu %q, %v, %v", statement, args, err)
		}
	}
}
