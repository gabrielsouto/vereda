<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Controller\Controller;
use Cake\ORM\Query\SelectQuery;
use Cake\View\JsonView;

final class PedidosController extends Controller
{
    public function view(string $id): void
    {
        $pedido = null;
        if (preg_match('/^\+?[0-9]+\z/', $id) && (int)$id > 0 && (int)$id <= 2147483647) {
            $pedido = $this->fetchTable('Pedidos')->find()
                ->select(['Pedidos.id', 'Pedidos.cliente_id', 'Pedidos.funcionario_id',
                    'Clientes.id', 'Clientes.nome', 'Funcionarios.id', 'Funcionarios.nome'])
                ->contain([
                    'Clientes',
                    'Funcionarios',
                    'Itens' => static fn (SelectQuery $q) => $q->select([
                        'Itens.id', 'Itens.pedido_id', 'Itens.livro_id', 'Itens.quantidade', 'Livros.id', 'Livros.titulo',
                    ])->contain('Livros'),
                ])
                ->where(['Pedidos.id' => (int)$id])
                ->first();
        }
        if ($pedido === null) {
            $this->setResponse($this->getResponse()->withStatus(404));
            $pedido = ['error' => 'Recurso não encontrado'];
        }
        $this->set(compact('pedido'));
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'pedido');
    }
}
