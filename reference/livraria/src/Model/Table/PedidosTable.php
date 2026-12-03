<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Query\SelectQuery;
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

    public function movimentosPorCliente(bool $unicos, string $cliente, int $minimo, int $unidades): SelectQuery
    {
        $db = $this->getConnection();
        $pedidos = $db->selectQuery()->select(['cliente_id' => 'pedido.cliente_id', 'pedido_id' => 'pedido.id'])
            ->from('pedido')->where(['pedido.id >' => 0], ['pedido.id' => 'integer']);
        $devolucoes = $db->selectQuery()->from('devolucao');
        $devolucoes->innerJoin('pedido', ['pedido.id' => $devolucoes->identifier('devolucao.pedido_id')])
            ->where(['devolucao.quantidade >=' => $unidades], ['devolucao.quantidade' => 'integer']);
        $soma = clone $devolucoes;
        $soma->select(['unidades' => $soma->func()->sum('devolucao.quantidade')])
            ->where(['pedido.cliente_id' => $soma->identifier('mov.cliente_id')]);
        $devolucoes->select(['cliente_id' => 'pedido.cliente_id', 'pedido_id' => 'pedido.id']);
        if ($unicos) {
            $pedidos->union($devolucoes);
        } else {
            $pedidos->unionAll($devolucoes);
        }
        $clientes = $db->selectQuery()->select(['cliente.id'])->from('cliente');
        $clientes->where(['cliente.id' => $clientes->identifier('mov.cliente_id'), 'cliente.nome LIKE' => $cliente],
            ['cliente.nome' => 'string']);
        $query = $this->find()->from(['mov' => $pedidos], true)->disableHydration();
        $contagem = $query->func()->count('mov.pedido_id');

        return $query->select(['cliente_id' => 'mov.cliente_id', 'movimentos' => $contagem, 'unidades_devolvidas' => $soma])
            ->where($query->expr()->exists($clientes))
            ->groupBy('mov.cliente_id')->having($query->expr()->gte(clone $contagem, $minimo, 'integer'))
            ->orderByAsc('mov.cliente_id');
    }
}
