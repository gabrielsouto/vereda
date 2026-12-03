// Package migrations declara as versões usadas para demonstrar o runner e o Bake.
package migrations

import "github.com/gabrielsouto/vereda/migrate"

// Notes parte de uma base vazia e define uma nota com título único.
func Notes(dialect migrate.Dialect) []migrate.Migration {
	identity := "INTEGER PRIMARY KEY"
	switch dialect {
	case migrate.SQLServer:
		identity = "INTEGER IDENTITY(1,1) PRIMARY KEY"
	case migrate.MySQL:
		identity = "INTEGER AUTO_INCREMENT PRIMARY KEY"
	}
	return []migrate.Migration{
		{
			Version: 1, Name: "criar notas",
			Up:   []string{"CREATE TABLE notes (id " + identity + ", title VARCHAR(150) NOT NULL UNIQUE)"},
			Down: []string{"DROP TABLE notes"},
		},
		{
			Version: 2, Name: "adicionar descrição",
			Up:   []string{"ALTER TABLE notes ADD description VARCHAR(250) NULL"},
			Down: []string{"ALTER TABLE notes DROP COLUMN description"},
		},
	}
}
