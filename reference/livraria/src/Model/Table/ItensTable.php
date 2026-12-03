<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

final class ItensTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('item_pedido');
        $this->setEntityClass(\App\Model\Entity\ItemPedido::class);
        $this->belongsTo('Livros', ['foreignKey' => 'livro_id', 'joinType' => 'INNER', 'propertyName' => 'livro']);
        $this->belongsTo('Pedidos', ['foreignKey' => 'pedido_id']);
        $this->hasMany('Notas', ['foreignKey' => 'item_id', 'dependent' => true, 'saveStrategy' => 'replace', 'sort' => ['Notas.id' => 'ASC']]);
    }
}
