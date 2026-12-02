// Package data cria uma massa sintética a partir das cardinalidades da livraria.
package data

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"strings"
)

//go:embed schema.sql
var schema string

// Prepare cria tabelas e registros em um banco vazio. Os lotes usam somente
// valores gerados aqui. Cada livro tem de zero a três autores.
func Prepare(ctx context.Context, db *sql.DB, livros int) error {
	if livros < 4 || livros > 100_000 {
		return fmt.Errorf("quantidade de livros fora do intervalo de 4 a 100000")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range strings.Split(schema, ";") {
		if stmt = strings.TrimSpace(stmt); stmt != "" {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("criar esquema da livraria: %w", err)
			}
		}
	}
	insert := func(table string, rows []string) error {
		for from := 0; from < len(rows); from += 250 {
			stmt := "INSERT INTO " + table + " VALUES " + strings.Join(rows[from:min(from+250, len(rows))], ", ")
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("preencher %s: %w", table, err)
			}
		}
		return nil
	}
	rows := func(n int, row func(int) string) []string {
		result := make([]string, n)
		for i := range result {
			result[i] = row(i + 1)
		}
		return result
	}
	if err := insert("editora", rows(20, func(id int) string {
		return fmt.Sprintf("(%d, 'Editora %02d')", id, id)
	})); err != nil {
		return err
	}
	if err := insert("autor", rows(200, func(id int) string {
		return fmt.Sprintf("(%d, 'Autor %03d')", id, id)
	})); err != nil {
		return err
	}
	if err := insert("livro", rows(livros, func(id int) string {
		return fmt.Sprintf("(%d, 'Livro %06d', %d.90, '%013d', 1, '%d', %d)", id, id, 20+id%100, id, 2000+id%26, 1+(id-1)%20)
	})); err != nil {
		return err
	}
	links := make([]string, 0, livros*2)
	for livro := 1; livro <= livros; livro++ {
		for j := 0; j < livro%4; j++ {
			autor := (livro+j*17-1)%200 + 1
			links = append(links, fmt.Sprintf("(%d, %d, %d)", len(links)+1, autor, livro))
		}
	}
	if err := insert("autor_livro", links); err != nil {
		return err
	}
	if err := insert("funcionario", []string{
		"(1, 'Gerente 01', NULL)", "(2, 'Funcionario 02', 1)", "(3, 'Funcionario 03', 1)",
	}); err != nil {
		return err
	}
	if err := insert("habilitacao", []string{"(1, '00000000001', 'B', 2)"}); err != nil {
		return err
	}
	if err := insert("cliente", []string{"(1, 'Cliente 01')", "(2, 'Cliente 02')"}); err != nil {
		return err
	}
	if err := insert("pedido", []string{
		"(1, '2025-01-01T12:00:00', 1, 2)", "(2, '2025-01-02T12:00:00', 2, 3)",
	}); err != nil {
		return err
	}
	if err := insert("item_pedido", []string{"(1, 1, 1, 2)", "(2, 1, 3, 1)"}); err != nil {
		return err
	}
	return tx.Commit()
}
