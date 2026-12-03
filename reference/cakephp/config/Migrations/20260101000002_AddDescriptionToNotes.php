<?php
declare(strict_types=1);

use Migrations\BaseMigration;

class AddDescriptionToNotes extends BaseMigration
{
    public function change(): void
    {
        $this->table('notes')
            ->addColumn('description', 'string', ['limit' => 250, 'null' => true])
            ->update();
    }
}
