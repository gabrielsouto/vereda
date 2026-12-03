<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\Datasource\EntityInterface;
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
            'saveStrategy' => 'replace',
        ]);
    }

    public function lerGrafo(int $id, string $strategy = 'select', ?int $minimo = null, ?int $notasDe = null): array
    {
        $pedido = $this->find()->select(['Pedidos.id', 'Pedidos.funcionario_id'])
            ->where(['Pedidos.id' => $id])->contain([
                'Itens' => [
                    'strategy' => $strategy,
                    'queryBuilder' => static function (SelectQuery $q) use ($minimo): SelectQuery {
                        $q->select(['Itens.id', 'Itens.pedido_id', 'Itens.livro_id', 'Itens.quantidade']);

                        return $minimo === null ? $q : $q->where(['Itens.quantidade >=' => $minimo]);
                    },
                    'Notas' => [
                        'strategy' => $strategy,
                        'queryBuilder' => static function (SelectQuery $q) use ($notasDe): SelectQuery {
                            $q->select(['Notas.item_id', 'Notas.funcionario_id', 'Notas.texto']);

                            return $notasDe === null ? $q : $q->where(['Notas.funcionario_id' => $notasDe]);
                        },
                    ],
                ],
            ])->firstOrFail();

        return [
            'id' => $pedido->id,
            'funcionario_id' => $pedido->funcionario_id,
            'itens' => array_map(static fn (EntityInterface $item): array => [
                'livro_id' => $item->livro_id,
                'quantidade' => $item->quantidade,
                'notas' => array_map(static fn (EntityInterface $nota): array => [
                    'funcionario_id' => $nota->funcionario_id,
                    'texto' => $nota->texto,
                ], $item->notas),
            ], $pedido->itens),
        ];
    }

    public function editarGrafo(int $id, ?int $funcionario, ?array $itens): array
    {
        $db = $this->getConnection();

        return $db->transactional(function () use ($db, $id, $funcionario, $itens): array {
            $db->execute('UPDATE pedido SET data = data WHERE id = :id', ['id' => $id], ['id' => 'integer']);
            $pedido = $this->get($id, contain: $itens === null ? [] : ['Itens']);
            if ($funcionario !== null) {
                $pedido->set('funcionario_id', $funcionario);
            }
            if ($itens !== null) {
                $atuais = [];
                foreach ($pedido->itens as $item) {
                    $atuais[$item->livro_id] = $item;
                }
                $itemsTable = $this->getAssociation('Itens')->getTarget();
                $notesTable = $itemsTable->getAssociation('Notas')->getTarget();
                $children = [];
                foreach ($itens as $input) {
                    $item = $atuais[$input['livro_id']] ?? $itemsTable->newEmptyEntity();
                    $item->set('livro_id', $input['livro_id'])->set('quantidade', $input['quantidade']);
                    if (isset($input['notas'])) {
                        $notas = [];
                        foreach ($input['notas'] as $nota) {
                            $notas[] = $notesTable->newEmptyEntity()->set($nota, ['guard' => false]);
                        }
                        $item->set('notas', $notas)->setDirty('notas', true);
                    }
                    $children[] = $item;
                }
                $pedido->set('itens', $children)->setDirty('itens', true);
            }
            $this->saveOrFail($pedido, ['atomic' => false, 'associated' => $itens === null ? [] : ['Itens.Notas']]);

            return $this->lerGrafo($id);
        });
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
