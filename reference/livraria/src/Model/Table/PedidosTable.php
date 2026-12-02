<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

final class PedidosTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('pedido');
        $this->belongsTo('Clientes', ['foreignKey' => 'cliente_id', 'joinType' => 'INNER', 'propertyName' => 'cliente']);
        $this->belongsTo('Funcionarios', ['foreignKey' => 'funcionario_id', 'joinType' => 'INNER', 'propertyName' => 'funcionario']);
        $this->hasMany('Itens', [
            'foreignKey' => 'pedido_id',
            'sort' => ['Itens.id' => 'ASC'],
        ]);
    }
}
