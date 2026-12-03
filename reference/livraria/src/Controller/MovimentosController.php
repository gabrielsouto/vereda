<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Controller\Controller;
use Cake\Datasource\Paging\Exception\PageOutOfBoundsException;
use Cake\Datasource\Paging\NumericPaginator;
use Cake\View\JsonView;

final class MovimentosController extends Controller
{
    private const PAGING = [
        'count', 'totalCount', 'perPage', 'pageCount', 'currentPage',
        'requestedPage', 'start', 'end', 'hasPrevPage', 'hasNextPage',
    ];

    public function index(): void
    {
        $params = $this->request->getQueryParams();
        $builder = $this->viewBuilder()->setClassName(JsonView::class);
        $cliente = $params['cliente'] ?? '%';
        $unicos = $params['unicos'] ?? '0';
        $minimo = $params['minimo'] ?? '1';
        $unidades = $params['unidades'] ?? '1';
        if (!is_string($cliente) || !in_array($unicos, ['0', '1'], true) ||
            !$this->inteiroPositivo($minimo) || !$this->inteiroPositivo($unidades)
        ) {
            $this->setResponse($this->getResponse()->withStatus(422));
            $this->set('erro', ['errors' => ['filtros' => ['formato' => 'Filtros de movimentos inválidos']]]);
            $builder->setOption('serialize', 'erro');

            return;
        }
        $query = $this->fetchTable('Pedidos')->movimentosPorCliente($unicos === '1', $cliente, (int)$minimo, (int)$unidades);
        try {
            $result = (new NumericPaginator())->paginate($query, array_intersect_key($params, ['page' => true, 'limit' => true]),
                ['limit' => 20, 'maxLimit' => 100]);
        } catch (PageOutOfBoundsException) {
            $this->setResponse($this->getResponse()->withStatus(404));
            $this->set('erro', ['error' => 'Recurso não encontrado']);
            $builder->setOption('serialize', 'erro');

            return;
        }
        $clientes = [];
        foreach ($result as $row) {
            $clientes[] = [
                'cliente_id' => (int)$row['cliente_id'],
                'movimentos' => (int)$row['movimentos'],
                'unidades_devolvidas' => $row['unidades_devolvidas'] === null ? null : (int)$row['unidades_devolvidas'],
            ];
        }
        $paging = array_intersect_key($result->pagingParams(), array_flip(self::PAGING));
        $this->set(compact('clientes', 'paging'));
        $builder->setOption('serialize', ['clientes', 'paging']);
    }

    private function inteiroPositivo(mixed $raw): bool
    {
        return is_string($raw) && preg_match('/^[0-9]{1,9}\z/', $raw) && (int)$raw > 0;
    }
}
