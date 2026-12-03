package cadastro

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/web"
	"github.com/go-sql-driver/mysql"
	"modernc.org/sqlite"
)

// Register instala a API administrativa. Os handlers públicos usados pelo
// benchmark conservam os seus próprios contratos e projeções.
func Register(mux *http.ServeMux, db orm.Queryer, dialeto orm.Dialect, escrita bool) {
	registrarTela(mux)
	c := Cadastro{db, dialeto}
	mux.HandleFunc("GET /api/catalogo", func(w http.ResponseWriter, _ *http.Request) {
		itens := make([]Recurso, 0, len(catalogo))
		for _, original := range catalogo {
			item := *original
			item.Relacoes = original.relacoes()
			itens = append(itens, item)
		}
		web.ReplyJSON(w, http.StatusOK, map[string]any{"recursos": itens, "escrita": escrita}, nil)
	})
	mux.HandleFunc("GET /api/{recurso}", c.serve)
	mux.HandleFunc("GET /api/{recurso}/{id}", c.serve)
	mux.HandleFunc("GET /api/{recurso}/{id}/relacoes/{relacao}", c.serve)

	mutacao := SomenteEscrita(escrita, http.HandlerFunc(c.serve))
	for _, pattern := range []string{"POST /api/{recurso}", "PUT /api/{recurso}/{id}", "DELETE /api/{recurso}/{id}"} {
		mux.Handle(pattern, mutacao)
	}
}

// SomenteEscrita aplica a configuração e a origem das escritas do laboratório.
func SomenteEscrita(escrita bool, handler http.Handler) http.Handler {
	mutacao := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !escrita {
			web.ReplyJSON(w, 0, nil, web.ErrForbidden)
			return
		}
		handler.ServeHTTP(w, r)
	})
	protecao := http.NewCrossOriginProtection()
	protecao.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		web.ReplyJSON(w, 0, nil, web.ErrForbidden)
	}))
	return protecao.Handler(mutacao)
}

func (c Cadastro) serve(w http.ResponseWriter, req *http.Request) {
	r := recurso(req.PathValue("recurso"))
	if r == nil {
		web.ReplyJSON(w, 0, nil, web.ErrNotFound)
		return
	}
	var id int64
	if raw := req.PathValue("id"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || !valido(parsed) {
			web.ReplyJSON(w, 0, nil, web.ErrNotFound)
			return
		}
		id = parsed
	}
	ctx := req.Context()
	var resultado any
	var err error
	status := http.StatusOK
	switch req.Method {
	case http.MethodGet, http.MethodHead:
		switch {
		case id == 0:
			resultado, err = c.listar(ctx, r, req.URL.Query())
		case req.PathValue("relacao") != "":
			resultado, err = c.relacionados(ctx, r, id, req.PathValue("relacao"), req.URL.Query())
		default:
			resultado, err = c.detalhe(ctx, r, id)
		}
	case http.MethodPost, http.MethodPut:
		var entrada Entrada
		dec := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<20))
		if dec.Decode(&entrada) != nil || entrada == nil || dec.Decode(new(any)) != io.EOF {
			web.ReplyJSON(w, 0, nil, web.ErrBadRequest)
			return
		}
		registro, saveErr := c.salvar(ctx, r, id, entrada)
		resultado, err = registro, saveErr
		if req.Method == http.MethodPost && err == nil {
			status = http.StatusCreated
			w.Header().Set("Location", fmt.Sprintf("/api/%s/%d", r.Nome, registro["id"]))
		}
	case http.MethodDelete:
		err = c.tabela(r).DeleteByID(ctx, id)
		status = http.StatusNoContent
	}
	web.ReplyJSON(w, status, resultado, traduzirErro(err))
}

func traduzirErro(err error) error {
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, orm.ErrPageOutOfBounds) {
		return web.ErrNotFound
	}
	var server interface{ SQLErrorNumber() int32 }
	if errors.As(err, &server) {
		switch server.SQLErrorNumber() {
		case 547, 2601, 2627:
			return web.ErrConflict
		}
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		switch mysqlErr.Number {
		case 1062, 1451, 1452:
			return web.ErrConflict
		}
	}
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) && sqliteErr.Code()&0xff == 19 {
		return web.ErrConflict
	}
	return err
}
