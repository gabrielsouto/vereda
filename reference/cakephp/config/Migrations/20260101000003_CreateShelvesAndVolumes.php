<?php
declare(strict_types=1);

use Migrations\BaseMigration;

/**
 * Mesma versão 3 do CMS Go (examples/cms/migrations/shelves.go): nomes de
 * índices e da chave estrangeira explícitos para a introspecção comparar.
 */
class CreateShelvesAndVolumes extends BaseMigration
{
    public function change(): void
    {
        $this->table('shelves', ['id' => false, 'primary_key' => ['id']])
            ->addColumn('id', 'integer', ['identity' => true, 'null' => false])
            ->addColumn('code', 'string', ['limit' => 20, 'null' => false])
            ->addColumn('title', 'string', ['limit' => 150, 'null' => false])
            ->addIndex(['code'], ['unique' => true, 'name' => 'shelves_code_unique'])
            ->create();

        $this->table('volumes', ['id' => false, 'primary_key' => ['id']])
            ->addColumn('id', 'integer', ['identity' => true, 'null' => false])
            ->addColumn('shelf_id', 'integer', ['null' => false])
            ->addColumn('title', 'string', ['limit' => 150, 'null' => false])
            ->addColumn('price', 'decimal', ['precision' => 10, 'scale' => 2, 'null' => true])
            ->addColumn('available', 'boolean', ['null' => false])
            ->addColumn('acquired_on', 'date', ['null' => true])
            ->addIndex(['shelf_id'], ['name' => 'volumes_shelf_idx'])
            ->addIndex(['shelf_id', 'title'], ['unique' => true, 'name' => 'volumes_shelf_title_unique'])
            ->addForeignKey('shelf_id', 'shelves', 'id', ['delete' => 'CASCADE', 'constraint' => 'volumes_shelf_fk'])
            ->create();
    }
}
