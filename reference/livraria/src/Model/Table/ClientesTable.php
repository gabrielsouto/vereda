<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

final class ClientesTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('cliente');
        $this->hasMany('Pedidos', ['foreignKey' => 'cliente_id']);
    }
}
