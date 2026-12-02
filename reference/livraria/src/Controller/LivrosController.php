<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Controller\Controller;
use Cake\Http\Exception\NotFoundException;
use Cake\ORM\Query\SelectQuery;
use Cake\View\JsonView;

final class LivrosController extends Controller
{
    private const PAGING = [
        'count', 'totalCount', 'perPage', 'pageCount', 'currentPage',
        'requestedPage', 'start', 'end', 'hasPrevPage', 'hasNextPage',
    ];

    public function index(): void
    {
        $query = $this->fetchTable('Livros')->find()
            ->select(['Livros.id', 'Livros.titulo', 'Livros.editora_id', 'Editoras.id', 'Editoras.nome'])
            ->contain([
                'Editoras',
                'Autores' => static fn (SelectQuery $q) => $q->select(['Autores.id', 'Autores.nome']),
            ])
            ->orderBy(['Livros.id' => 'ASC']);

        $raw = $this->request->getQuery('editora_id');
        if (is_string($raw) && preg_match('/^\+?[0-9]+\z/', $raw) && (int)$raw > 0 && (int)$raw <= 2147483647) {
            $query->where(['Livros.editora_id' => (int)$raw]);
        }

        $builder = $this->viewBuilder()->setClassName(JsonView::class);
        try {
            $livros = $this->paginate($query, ['limit' => 20, 'maxLimit' => 100]);
        } catch (NotFoundException) {
            $this->setResponse($this->getResponse()->withStatus(404));
            $this->set('erro', ['error' => 'Recurso não encontrado']);
            $builder->setOption('serialize', 'erro');

            return;
        }
        $paging = array_intersect_key($livros->pagingParams(), array_flip(self::PAGING));
        $this->set(compact('livros', 'paging'));
        $builder->setOption('serialize', ['livros', 'paging']);
    }
}
