<?php
declare(strict_types=1);

use Migrations\BaseMigration;

class CreateNotes extends BaseMigration
{
    public function change(): void
    {
        $this->table('notes')
            ->addColumn('title', 'string', ['limit' => 150, 'null' => false])
            ->addIndex(['title'], ['unique' => true])
            ->create();
    }
}
