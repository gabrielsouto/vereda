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
func Prepare(ctx context.Context, db *sql.DB, livros int, driver string) error {
	if livros < 4 || livros > 100_000 {
		return fmt.Errorf("quantidade de livros fora do intervalo de 4 a 100000")
	}
	var primaryKey string
	switch driver {
	case "sqlite":
		primaryKey = "id INTEGER PRIMARY KEY AUTOINCREMENT"
	case "sqlserver":
		primaryKey = "id INT IDENTITY(1,1) NOT NULL PRIMARY KEY"
	case "mysql":
		primaryKey = "id INT NOT NULL AUTO_INCREMENT PRIMARY KEY"
	default:
		return fmt.Errorf("driver da livraria desconhecido: %q", driver)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ddl := strings.ReplaceAll(schema, "id INT NOT NULL PRIMARY KEY", primaryKey)
	if driver == "sqlite" {
		// SQLite trata DECIMAL como afinidade numérica e pode perder dígitos.
		ddl = strings.Replace(ddl, "preco DECIMAL(18,2)", "preco TEXT", 1)
		ddl = strings.Replace(ddl, "valor DECIMAL(18,4)", "valor TEXT", 1)
	}
	if driver != "sqlserver" {
		ddl = strings.Replace(ddl, "ativa BIT", "ativa BOOLEAN", 1)
	}
	for _, stmt := range strings.Split(ddl, ";") {
		if stmt = strings.TrimSpace(stmt); stmt != "" {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("criar esquema da livraria: %w", err)
			}
		}
	}
	insert := func(table, columns string, rows []string) error {
		if driver == "sqlserver" {
			if _, err := tx.ExecContext(ctx, "SET IDENTITY_INSERT "+table+" ON"); err != nil {
				return err
			}
		}
		for from := 0; from < len(rows); from += 250 {
			stmt := "INSERT INTO " + table + " (" + columns + ") VALUES " + strings.Join(rows[from:min(from+250, len(rows))], ", ")
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("preencher %s: %w", table, err)
			}
		}
		if driver == "sqlserver" {
			_, err := tx.ExecContext(ctx, "SET IDENTITY_INSERT "+table+" OFF")
			return err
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
	if err := insert("editora", "id, nome, website, cnpj, endereco", rows(20, func(id int) string {
		return fmt.Sprintf("(%d, 'Editora %02d', 'https://editora-%02d.example.org', '%014d', 'Endereco ficticio %02d')", id, id, id, id, id)
	})); err != nil {
		return err
	}
	if err := insert("autor", "id, nome", rows(200, func(id int) string {
		return fmt.Sprintf("(%d, 'Autor %03d')", id, id)
	})); err != nil {
		return err
	}
	if err := insert("livro", "id, titulo, preco, isbn, edicao, ano_publicacao, editora_id", rows(livros, func(id int) string {
		return fmt.Sprintf("(%d, 'Livro %06d', '%d.90', '%013d', 1, '%d', %d)", id, id, 20+id%100, id, 2000+id%26, 1+(id-1)%20)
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
	if err := insert("autor_livro", "id, autor_id, livro_id", links); err != nil {
		return err
	}
	if err := insert("funcionario", "id, nome, cpf, gerente_id", []string{
		"(1, 'Gerente 01', '00000000001', NULL)", "(2, 'Funcionario 02', '00000000002', 1)", "(3, 'Funcionario 03', '00000000003', 1)",
	}); err != nil {
		return err
	}
	if err := insert("habilitacao", "id, numero, categoria, funcionario_id", []string{"(1, '00000000001', 'B', 2)"}); err != nil {
		return err
	}
	if err := insert("cliente", "id, nome, cpf, telefone", []string{
		"(1, 'Cliente 01', '00000000004', '0000000001')", "(2, 'Cliente 02', '00000000005', '0000000002')",
	}); err != nil {
		return err
	}
	if err := insert("pedido", "id, data, cliente_id, funcionario_id", []string{
		"(1, '2025-01-01T12:00:00', 1, 2)", "(2, '2025-01-02T12:00:00', 2, 3)",
	}); err != nil {
		return err
	}
	if err := insert("item_pedido", "id, pedido_id, livro_id, quantidade", []string{"(1, 1, 1, 2)", "(2, 1, 3, 1)"}); err != nil {
		return err
	}
	if err := insert("nota_item", "id, item_id, funcionario_id, texto", []string{"(1, 1, 2, 'Separar para retirada')", "(2, 1, 3, 'Conferir a embalagem')", "(3, 2, 2, 'Embalar em separado')"}); err != nil {
		return err
	}
	if err := insert("devolucao", "id, pedido_id, quantidade", []string{"(1, 1, 1)", "(2, 1, 2)"}); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO tarifa_editora (editora_id, vigente_em, valor, ativa, observacao) VALUES
		(1, '2025-01-01', '12.4500', 1, 'Tarifa inicial'),
		(1, '2025-01-02', '99999999999999.1234', 1, NULL),
		(1, '2025-08-01', '42.5000', 1, NULL),
		(2, '2025-01-02', '10.0010', 0, '')`)
	if err != nil {
		return err
	}
	return tx.Commit()
}
