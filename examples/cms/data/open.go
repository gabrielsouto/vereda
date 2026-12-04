package data

import (
	"context"
	"database/sql"
	"os"

	"github.com/gabrielsouto/vereda/lock"
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/queue"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
)

type Connection struct {
	DB      *sql.DB
	Dialect orm.Dialect
	Queries orm.Queryer
	// Driver nomeia o banco para os pacotes que geram SQL próprio, como lock.
	Driver migrate.Dialect
}

// Locks usa a tabela vereda_locks da base, compartilhada pelo servidor e pelo
// console, com o prefixo cms_.
func (c Connection) Locks() *lock.Locker {
	return &lock.Locker{Engine: lock.SQL{DB: c.DB, Dialect: c.Driver}, Prefix: "cms_"}
}

// Jobs usa a tabela vereda_jobs da base, a mesma da DatabaseQueue da
// referência CakePHP.
func (c Connection) Jobs() queue.SQL {
	return queue.SQL{DB: c.DB, Dialect: c.Driver}
}

// Open conecta o CMS ao primeiro banco configurado. Sem DSN usa o SQLite
// em memória com os dados de demonstração. O chamador fecha o banco.
func Open(ctx context.Context) (Connection, error) {
	var db *sql.DB
	var err error
	dialect, driver := orm.SQLite, migrate.SQLite
	positional := false
	if dsn := os.Getenv("CMS_SQLSERVER_DSN"); dsn != "" {
		db, err = sql.Open("sqlserver", dsn)
		dialect, driver = orm.SQLServer, migrate.SQLServer
	} else if dsn := os.Getenv("CMS_MYSQL_DSN"); dsn != "" {
		db, err = sql.Open("mysql", dsn)
		dialect, driver = orm.MySQL, migrate.MySQL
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
	return Connection{db, dialect, queries, driver}, nil
}
