package main

import (
	"context"
	"database/sql"
	"flag"
	"log"
	"os"
	"time"

	"github.com/gabrielsouto/vereda/examples/livraria/data"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
)

func main() {
	livros := flag.Int("livros", 20_000, "quantidade de livros fictícios")
	flag.Parse()
	driver, dsn := "sqlserver", os.Getenv("LIVRARIA_SQLSERVER_DSN")
	if dsn == "" {
		driver, dsn = "mysql", os.Getenv("LIVRARIA_MYSQL_DSN")
	}
	if dsn == "" {
		log.Fatal("configure a conexão com um banco vazio da livraria")
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := data.Prepare(ctx, db, *livros, driver); err != nil {
		log.Fatal(err)
	}
	log.Printf("livraria populada com %d livros fictícios", *livros)
}
