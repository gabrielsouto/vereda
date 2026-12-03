package data

import (
	"context"
	"database/sql"
	"os"

	"github.com/gabrielsouto/vereda/orm"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
)

type Connection struct {
	DB      *sql.DB
	Dialect orm.Dialect
	Queries orm.Queryer
}

// Open conecta o CMS ao primeiro banco configurado. Sem DSN usa o SQLite
// em memória com os dados de demonstração. O chamador fecha o banco.
func Open(ctx context.Context) (Connection, error) {
	var db *sql.DB
	var err error
	dialect := orm.SQLite
	positional := false
	if dsn := os.Getenv("CMS_SQLSERVER_DSN"); dsn != "" {
		db, err = sql.Open("sqlserver", dsn)
		dialect = orm.SQLServer
	} else if dsn := os.Getenv("CMS_MYSQL_DSN"); dsn != "" {
		db, err = sql.Open("mysql", dsn)
		dialect = orm.MySQL
		positional = true
	} else {
		db, err = Demo(ctx)
	}
	if err != nil {
		return Connection{}, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return Connection{}, err
	}
	var queries orm.Queryer = db
	if positional {
		queries = orm.Positional(db)
	}
	return Connection{db, dialect, queries}, nil
}
