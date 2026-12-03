<?php
declare(strict_types=1);

namespace App\Controller;

use App\Service\CatalogPluginService;
use Cake\View\JsonView;

final class CatalogPluginController extends AppController
{
    public function initialize(): void
    {
        parent::initialize();
        $this->Authentication->allowUnauthenticated(['index']);
    }

    public function index(CatalogPluginService $catalog): void
    {
        $titles = $this->fetchTable('Articles')->find()->orderByAsc('Articles.id')
            ->all()->extract('title')->toList();
        $this->set('result', [
            'label' => $catalog->label,
            'attempts' => $catalog->attempts,
            'phases' => $catalog->phases,
            'articles' => $titles,
        ]);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
