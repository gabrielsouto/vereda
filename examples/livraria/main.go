package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gabrielsouto/vereda/examples/livraria/cadastro"
	"github.com/gabrielsouto/vereda/examples/livraria/controller"
	"github.com/gabrielsouto/vereda/examples/livraria/data"
	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/web"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
	_ "modernc.org/sqlite"
)

func routes(db orm.Queryer, dialect orm.Dialect, escrita bool) http.Handler {
	livros := controller.LivrosController{Livros: table.NewLivros(db, dialect)}
	funcionarios := controller.FuncionariosController{Funcionarios: table.NewFuncionarios(db)}
	pedidos := controller.PedidosController{Pedidos: table.NewPedidos(db)}
	relatorios := controller.RelatoriosController{Editoras: table.EditorasTable{DB: db}}
	movimentos := controller.MovimentosController{Pedidos: pedidos.Pedidos, Dialect: dialect}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livros", web.JSON(web.Query(livros.Index)))
	mux.HandleFunc("GET /funcionarios", web.JSON(web.Query(funcionarios.Index)))
	mux.HandleFunc("GET /pedidos/{id}", web.JSON(web.Param("id", pedidos.View)))
	grafos := controller.PedidoGrafoController{Pedidos: pedidos.Pedidos, Dialect: dialect}
	mux.HandleFunc("GET /pedidos/{id}/grafo", web.JSON(grafos.View))
	mux.Handle("PUT /pedidos/{id}/grafo", cadastro.SomenteEscrita(escrita, http.HandlerFunc(grafos.Edit)))
	mux.HandleFunc("GET /relatorios/livros-por-editora", web.JSON(web.Query(relatorios.LivrosPorEditora)))
	mux.HandleFunc("GET /relatorios/precos-por-editora", web.JSON(web.Query(relatorios.PrecosPorEditora)))
	mux.HandleFunc("GET /relatorios/movimentos-por-cliente", web.JSON(web.Query(movimentos.Index)))
	tarifas := controller.TarifasController{Tarifas: table.NewTarifas(db)}
	mux.HandleFunc("GET /tarifas/{editora}/{data}", web.JSON(tarifas.View))
	mux.Handle("PUT /tarifas/{editora}/{data}", cadastro.SomenteEscrita(escrita, http.HandlerFunc(tarifas.Edit)))
	mux.Handle("POST /tarifas/lote", cadastro.SomenteEscrita(escrita, web.JSONCommand(tarifas.Lote)))
	cadastro.Register(mux, db, dialect, escrita)
	return mux
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	driver, dsn, dialect := "sqlite", ":memory:", orm.SQLite
	if value := os.Getenv("LIVRARIA_SQLSERVER_DSN"); value != "" {
		driver, dsn, dialect = "sqlserver", value, orm.SQLServer
	} else if value := os.Getenv("LIVRARIA_MYSQL_DSN"); value != "" {
		driver, dsn, dialect = "mysql", value, orm.MySQL
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	if driver == "sqlite" {
		db.SetMaxOpenConns(1)
		if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
			return err
		}
		if err := data.Prepare(ctx, db, 40, driver); err != nil {
			return err
		}
	}
	if err := db.PingContext(ctx); err != nil {
		return err
	}
	var conn orm.Queryer = db
	if driver == "mysql" {
		conn = orm.Positional(db)
	}
	addr := os.Getenv("LIVRARIA_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	escrita := driver == "sqlite" || os.Getenv("LIVRARIA_ESCRITA") == "1"
	server := http.Server{Addr: addr, Handler: routes(conn, dialect, escrita), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Livraria em http://%s/livros", addr)
	return server.ListenAndServe()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
