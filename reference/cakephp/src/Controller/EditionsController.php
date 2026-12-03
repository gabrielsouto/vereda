<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Event\EventInterface;
use Cake\Http\Exception\NotFoundException;
use Cake\Routing\Router;
use Cake\View\JsonView;

final class EditionsController extends AppController
{
    private const EDITION_HOST = 'revista.example.org';
    private const ARCHIVE_HOST = 'arquivo.example.org';

    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['links', 'view', 'preview']);
    }

    public function links(): void
    {
        $params = ['id' => 10, '?' => ['q' => 'pauta recente'], '_ext' => 'json', '_method' => 'GET'];
        $destination = ['controller' => 'Editions', 'action' => 'view'];
        $absolute = ['_scheme' => 'https', '_port' => 443];
        $this->json([
            'by_name' => Router::url(['_name' => 'editions:json', '_host' => self::EDITION_HOST] + $absolute + $params),
            'by_destination' => Router::url($destination + ['_host' => self::EDITION_HOST] + $absolute + $params),
            'archive' => Router::url($destination + ['_host' => self::ARCHIVE_HOST] + $absolute + $params),
            'text' => Router::url($destination + ['_host' => self::EDITION_HOST, '_ext' => 'txt'] + $absolute + $params),
            'relative' => Router::url(['_name' => 'editions:preview'] + $params),
        ]);
    }

    public function preview(string $id): void
    {
        if ($this->request->getParam('_ext') !== 'json') {
            throw new NotFoundException();
        }
        $this->json($this->article($id, 'previa'));
    }

    public function view(string $id): void
    {
        $extension = $this->request->getParam('_ext');
        if ($extension !== 'txt' && $extension !== 'json') {
            throw new NotFoundException();
        }
        $edition = $this->request->getUri()->getHost() === self::ARCHIVE_HOST ? 'arquivo' : 'revista';
        $article = $this->article($id, $edition);
        if ($extension === 'txt') {
            $this->autoRender = false;
            $this->setResponse($this->getResponse()->withType('text/plain')->withStringBody(
                sprintf("%d | %s | %s\n", $article['id'], $article['title'], $article['q']),
            ));

            return;
        }
        $this->json($article);
    }

    private function article(string $id, string $edition): array
    {
        $article = $this->fetchTable('Articles')->get((int)$id);
        $query = $this->request->getQuery('q');

        return [
            'id' => (int)$article->id,
            'title' => $article->title,
            'edition' => $edition,
            'q' => is_string($query) ? $query : '',
        ];
    }

    private function json(array $data): void
    {
        $this->set('result', $data);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
