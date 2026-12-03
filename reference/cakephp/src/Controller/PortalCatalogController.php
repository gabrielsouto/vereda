<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\View\JsonView;
use Cake\View\XmlView;

final class PortalCatalogController extends AppController
{
    public function initialize(): void
    {
        parent::initialize();
        $this->Authentication->allowUnauthenticated(['index', 'article']);
        $this->viewBuilder()->setLayout('portal_catalog');
    }

    public function index(): void
    {
        $this->viewBuilder()->setTemplate('index');
    }

    public function article(string $id): void
    {
        $builder = $this->viewBuilder()->setTemplate('article');
        $extension = $this->getRequest()->getParam('_ext');
        $article = $this->fetchTable('Articles')->find()->where(['Articles.id' => (int)$id])->first();
        if ($article === null) {
            $message = 'Recurso não encontrado';
            $this->setResponse($this->getResponse()->withStatus(404)->withHeader('Cache-Control', 'private, no-store'));
            $builder->setTemplate('missing');
            $this->set('message', $message);
            $json = ['error' => $message];
            $xml = ['error' => ['message' => $message]];
        } else {
            $label = $this->getRequest()->getQuery('label');
            $json = ['id' => (int)$article->id, 'title' => $article->title, 'label' => is_string($label) ? $label : ''];
            $xml = ['article' => $json];
            $this->set('article', $json);
        }
        if ($extension === 'json') {
            $this->set('payload', $json);
            $builder->setClassName(JsonView::class)->setOption('serialize', 'payload');
        }
        if ($extension === 'xml') {
            $this->set('payload', $xml);
            $builder->setClassName(XmlView::class)->setOption('serialize', 'payload');
        }
    }
}
