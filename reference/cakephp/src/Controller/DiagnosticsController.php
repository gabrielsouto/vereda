<?php
declare(strict_types=1);

namespace App\Controller;

use App\Middleware\CorrelatedErrorMiddleware;
use Cake\Cache\Engine\ArrayEngine;
use Cake\Event\EventInterface;
use Cake\Http\Exception\ConflictException;
use Cake\Http\Exception\NotFoundException;
use Cake\Http\Exception\ServiceUnavailableException;
use Cake\Log\Log;
use Cake\View\JsonView;
use RuntimeException;

final class DiagnosticsController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        if (env('VEREDA_HTTP_DIAGNOSTICS') !== '1') {
            throw new NotFoundException();
        }
        $this->Authentication->allowUnauthenticated(['index', 'profile', 'secure']);
    }

    public function index(string $scenario): void
    {
        $this->request->allowMethod(['get']);
        switch ($scenario) {
            case 'domain':
                throw new ConflictException('estado interno: revisão editorial encerrada');
            case 'logging':
                // A consulta sai no escopo cake.database.queries, o evento no
                // escopo audit e o erro no log de erros, todos com o request_id.
                $q = (string)$this->request->getQuery('q', '');
                $found = $this->fetchTable('Articles')->find()
                    ->where(['Articles.title LIKE' => '%' . $q . '%'])->all()->count();
                Log::info(sprintf(
                    'consulta de diagnóstico q=%s token=%s results=%d',
                    $q,
                    (string)$this->request->getQuery('token', ''),
                    $found,
                ), ['scope' => ['audit']]);
                throw new ServiceUnavailableException('índice de busca fora do ar');
            case 'panic':
                throw new RuntimeException('detalhe privado do diagnóstico');
            case 'ok':
                if (CorrelatedErrorMiddleware::wantsJson($this->request)) {
                    $this->json('Diagnóstico HTTP');

                    return;
                }
                $this->viewBuilder()->setTemplate('index');

                return;
            default:
                throw new NotFoundException();
        }
    }

    public function secure(): void
    {
        $this->json(['status' => 'ok']);
    }

    public function profile(): void
    {
        $started = hrtime(true);
        $this->setResponse($this->getResponse()->withHeader('Cache-Control', 'private, no-store'));
        $id = $this->request->getQuery('article');
        if (!in_array($id, ['10', '20'], true)) {
            $this->setResponse($this->getResponse()->withStatus(422));
            $this->json(['error' => 'Artigo de diagnóstico inválido']);

            return;
        }
        $key = 'article-' . $id;
        $cache = new ArrayEngine();
        $cache->init([]);
        $before = $cache->get($key) !== null;
        $connection = $this->fetchTable('Articles')->getConnection();
        $statement = 'SELECT articles.title FROM articles WHERE articles.id = :id';
        $queryStarted = hrtime(true);
        $cursor = $connection->execute($statement, ['id' => (int)$id], ['id' => 'integer']);
        $duration = intdiv(hrtime(true) - $queryStarted, 1000);
        $article = $cursor->fetch('assoc');
        if ($article === false) {
            throw new NotFoundException();
        }
        $cache->set($key, $article['title']);
        $after = $cache->get($key) !== null;
        $this->json([
            'request_id' => $this->request->getAttribute('request_id'),
            'action' => 'Diagnostics.profile',
            'route' => 'GET /diagnostics/profile',
            'duration_us' => intdiv(hrtime(true) - $started, 1000),
            'queries' => [['statement' => $statement, 'duration_us' => $duration]],
            'cache' => [
                ['config' => 'profile', 'key' => $key, 'hit' => $before],
                ['config' => 'profile', 'key' => $key, 'hit' => $after],
            ],
        ]);
    }

    private function json(mixed $result): void
    {
        $this->set('result', $result);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
