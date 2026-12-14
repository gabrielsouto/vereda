package orm

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/url"
	"slices"
	"strings"
)

// Dialect guarda os trechos de SQL que mudam entre bancos, como os Drivers do Cake.
type Dialect struct {
	limit             func(statement string) string
	outputIdentity    bool
	returningIdentity bool
	quoteIdentifier   func(string) string
	setAll            bool
}

var (
	// SQLite usa LIMIT/OFFSET.
	SQLite = Dialect{
		limit: func(s string) string { return s + " LIMIT @limit OFFSET @offset" },
		quoteIdentifier: func(s string) string { return "\"" + s + "\"" },
	}
	// SQLServer usa OFFSET/FETCH, que exige ORDER BY na consulta.
	SQLServer = Dialect{
		limit:          func(s string) string { return s + " OFFSET @offset ROWS FETCH NEXT @limit ROWS ONLY" },
		outputIdentity: true,
		quoteIdentifier: func(s string) string { return "[" + s + "]" },
	}
)

// ErrPageOutOfBounds corresponde à PageOutOfBoundsException do Cake: a página
// pedida passa da última. O controller decide a resposta, em geral 404.
var ErrPageOutOfBounds = errors.New("orm: página fora do intervalo")

// PageSettings faz o papel da propriedade $paginate de um controller do Cake.
type PageSettings struct {
	Limit    int
	MaxLimit int
}

// PageRequest é a página, o limite e a ordenação já normalizados.
type PageRequest struct {
	Page  int
	Limit int
	// Sort e Direction vêm de ?sort=title&direction=desc; Sort vazio mantém a ordem da consulta.
	Sort      string
	Direction string
	// custom indica um limite diferente do padrão, que os links de página precisam repetir.
	custom bool
}

// Request lê page e limit da query string como o NumericPaginator do Cake 5:
// valores convertidos como (int) do PHP, página mínima 1 e limite entre 1 e MaxLimit.
func (s PageSettings) Request(query url.Values) PageRequest {
	req := PageRequest{Page: 1, Limit: s.Limit}
	if query.Has("page") {
		req.Page = phpInt(query.Get("page"))
	}
	if query.Has("limit") {
		req.Limit = phpInt(query.Get("limit"))
	}
	req.Page = max(req.Page, 1)
	req.Limit = max(min(req.Limit, s.MaxLimit), 1)
	req.custom = req.Limit != s.Limit
	// Como no Cake, a direção é asc salvo "desc"; a coluna é conferida em Paginate.
	if sort := query.Get("sort"); sort != "" {
		req.Sort, req.Direction = sort, "asc"
		if strings.EqualFold(query.Get("direction"), "desc") {
			req.Direction = "desc"
		}
	}
	return req
}

// Paging traz os mesmos nomes de PaginatedResultSet::pagingParams() do Cake.
type Paging struct {
	Count         int  `json:"count"`
	TotalCount    int  `json:"totalCount"`
	PerPage       int  `json:"perPage"`
	PageCount     int  `json:"pageCount"`
	CurrentPage   int  `json:"currentPage"`
	RequestedPage int  `json:"requestedPage"`
	Start         int  `json:"start"`
	End           int  `json:"end"`
	HasPrevPage   bool `json:"hasPrevPage"`
	HasNextPage   bool `json:"hasNextPage"`
	// Limit vale o limite pedido quando difere do padrão e 0 no caso contrário,
	// como o 'limit' de pagingParams(). Fica fora do JSON e entra nos links de página.
	Limit int `json:"-"`
	// Sort e Direction repetem a ordenação aceita, para os links de página e de coluna.
	Sort      string `json:"-"`
	Direction string `json:"-"`
}

type Page[T any] struct {
	Items  []T
	Paging Paging
}

// Paginate busca uma página e conta o total, nessa ordem, como o paginate() do Cake.
// A consulta precisa de ordem definida; sem ela, cada página poderia repetir linhas.
func (q Query[T]) Paginate(ctx context.Context, req PageRequest) (Page[T], error) {
	var page Page[T]
	q, err := q.beforeFind(ctx)
	if err != nil {
		return page, err
	}
	if !q.orderByID {
		return page, errors.New("orm: Paginate exige OrderByID")
	}
	if q.table.Dialect.limit == nil {
		return page, errors.New("orm: Table sem Dialect")
	}
	if req.Page < 1 || req.Limit < 1 {
		return page, errors.New("orm: PageRequest inválido; use PageSettings.Request")
	}

	// Uma coluna de ordenação fora da Projection é ignorada, como os campos que o
	// Cake não aceita em sort. A coluna aceita substitui a ordem por id.
	if req.Sort != "" && !slices.Contains(q.table.Columns, req.Sort) {
		req.Sort, req.Direction = "", ""
	}
	if req.Sort != "" {
		direction:="ASC"
		if strings.EqualFold(req.Direction,"desc"){direction="DESC"}
		q.orderBy = q.table.style().qualified(q.table.Name,req.Sort) + " " + direction
	}

	page.Items = make([]T, 0)
	// Uma página tão alta que o deslocamento não cabe em int já está fora do intervalo.
	if req.Page-1 <= math.MaxInt/req.Limit {
		offset := (req.Page - 1) * req.Limit
		args := append(append([]any(nil), q.args...), sql.Named("limit", req.Limit), sql.Named("offset", offset))
		items, err := q.list(ctx, q.table.Dialect.limit(q.statement("")), q.parentKeys("", true, args), args...)
		if err != nil {
			return page, err
		}
		page.Items = items
	}

	total, err := q.count(ctx)
	if err != nil {
		return page, err
	}

	return finishPage(page, req, total)
}

func finishPage[T any](page Page[T], req PageRequest, total int) (Page[T], error) {
	p := Paging{Count: len(page.Items), TotalCount: total, PerPage: req.Limit, RequestedPage: req.Page}
	if req.custom {
		p.Limit = req.Limit
	}
	p.Sort, p.Direction = req.Sort, req.Direction
	p.PageCount = 1
	if total > 0 {
		p.PageCount = 1 + (total-1)/req.Limit
	}
	p.CurrentPage = min(req.Page, p.PageCount)
	if p.Count > 0 {
		p.Start = (p.CurrentPage-1)*req.Limit + 1
		p.End = p.Start + p.Count - 1
	}
	p.HasPrevPage = p.CurrentPage > 1
	p.HasNextPage = p.CurrentPage < p.PageCount
	page.Paging = p
	if req.Page > p.CurrentPage {
		return page, ErrPageOutOfBounds
	}
	return page, nil
}

// count conta as linhas com o mesmo FROM, JOIN e WHERE da listagem, sem ORDER BY.
func (q Query[T]) count(ctx context.Context) (int, error) {
	rows, err := q.table.DB.QueryContext(ctx, "SELECT COUNT(*) FROM "+q.from()+q.whereSQL(""), q.args...)
	if err != nil {
		return 0, err
	}
	return scanCount(rows)
}

func scanCount(rows *sql.Rows) (int, error) {
	defer rows.Close()
	var total int
	if rows.Next() {
		if err := rows.Scan(&total); err != nil {
			return 0, err
		}
	}
	return total, rows.Err()
}

// phpInt converte como (int) no PHP: espaços iniciais, sinal opcional e os
// dígitos seguintes; o resto é ignorado. "3abc" vale 3, "abc" vale 0.
// Valores além do int saturam no limite, como no PHP de 64 bits.
// Diferença conhecida: o PHP 8 lê "1e3" como 1000; aqui vale 1.
func phpInt(s string) int {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '\v' || s[i] == '\f') {
		i++
	}
	negative := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		negative = s[i] == '-'
		i++
	}
	n := 0
	for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		d := int(s[i] - '0')
		if n > (math.MaxInt-d)/10 {
			if negative {
				return math.MinInt
			}
			return math.MaxInt
		}
		n = n*10 + d
	}
	if negative {
		return -n
	}
	return n
}

// ExplicitIdentity envolve um INSERT que traz a coluna id. No SQL Server a
// coluna IDENTITY só aceita valor com IDENTITY_INSERT ligado, como o Cake
// faz ao carregar fixtures; nos demais bancos o comando segue igual.
func (d Dialect) ExplicitIdentity(table, statement string) string {
	if !d.outputIdentity {
		return statement
	}
	return "SET IDENTITY_INSERT " + table + " ON; " + statement + "; SET IDENTITY_INSERT " + table + " OFF"
}
