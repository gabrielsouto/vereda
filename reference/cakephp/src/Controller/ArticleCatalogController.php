<?php
declare(strict_types=1);

namespace App\Controller;

use App\Service\CatalogLabels;
use Cake\Event\EventInterface;
use Cake\ORM\Table;
use Cake\View\JsonView;

final class ArticleCatalogController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['index']);
    }

    public function index(CatalogLabels $labels): void
    {
        $this->set('result', [
            'articles' => $this->catalog($this->fetchTable('Articles'), $labels),
            'lia_articles' => $this->catalog($this->fetchTable('LiaArticles'), $labels),
        ]);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }

    private function catalog(Table $table, CatalogLabels $labels): array
    {
        $out = [];
        foreach ($table->find()->orderByAsc($table->aliasField('id')) as $article) {
            $out[] = ['id' => (int)$article->id, 'title' => $labels->label($article->title)];
        }

        return $out;
    }
}
