<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Collection\Collection;
use Cake\Event\EventInterface;
use Cake\View\JsonView;

final class ArticleCollectionsController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['index']);
    }

    public function index(): void
    {
        $take = $this->request->getQuery('take', '100');
        if (!is_string($take) || !ctype_digit($take) || (int)$take > 100) {
            $this->json(['errors' => ['take' => ['range' => 'Informe um inteiro entre 0 e 100']]], 422);

            return;
        }

        $rows = [];
        if ((int)$take > 0) {
            $query = $this->fetchTable('Articles')->find()->contain(['Users'])->orderByAsc('Articles.id');
            $rows = (new Collection($query->all()))
                ->take((int)$take)
                ->map(fn($article) => [
                    'id' => (int)$article->id,
                    'title' => $article->title,
                    'author' => $article->user->email ?? '',
                ])
                ->toList();
        }

        $items = new Collection($rows);
        $this->json([
            'by_author' => (object)$items->groupBy('author')->toArray(),
            'by_id' => (object)$items->indexBy('id')->toArray(),
            'author_by_id' => (object)$items->combine('id', 'author')->toArray(),
            'totals' => $items->reduce(static function (array $total, array $article): array {
                $total['count']++;
                $total['title_chars'] += mb_strlen($article['title'], 'UTF-8');

                return $total;
            }, ['count' => 0, 'title_chars' => 0]),
        ]);
    }

    private function json(array $result, int $status = 200): void
    {
        $this->setResponse($this->getResponse()->withStatus($status));
        $this->set('result', $result);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
