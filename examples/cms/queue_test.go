package main

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/queue"
	"github.com/gabrielsouto/vereda/queue/queuetest"
)

func openJobsDB(t *testing.T) *sql.DB {
	t.Helper()
	db := openLockDB(t, filepath.Join(t.TempDir(), "jobs.sqlite"))
	backend := queue.SQL{DB: db, Dialect: migrate.SQLite}
	if err := backend.CreateTable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := backend.CreateTable(t.Context()); err != nil {
		t.Fatal("CreateTable deveria ser idempotente:", err)
	}
	return db
}

// A fila em SQL segue o mesmo contrato do backend em memória.
func TestFilaSQLSegueOContrato(t *testing.T) {
	queuetest.Contract(t, func() queue.Backend { return queue.SQL{DB: openJobsDB(t), Dialect: migrate.SQLite} })
}

// Workers em goroutines com conexões próprias disputam as mesmas linhas.
func TestFilaSQLWorkersConcorrentes(t *testing.T) {
	queuetest.Concurrent(t, queue.SQL{DB: openJobsDB(t), Dialect: migrate.SQLite}, 4, 30)
}
