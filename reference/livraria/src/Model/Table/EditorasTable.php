<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

final class EditorasTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('editora');
    }
}
