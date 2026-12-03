<?php
declare(strict_types=1);

namespace App\Controller;

use App\Model\Entity\Article;
use Authentication\Authenticator\HttpBasicAuthenticator;
use Cake\Event\EventInterface;
use Cake\Http\Response;

final class ArticleAccessController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['index', 'view']);
    }

    public function index(): Response
    {
        if (!$this->hasIdentity()) {
            return $this->unauthenticated();
        }
        $query = $this->Authorization->applyScope($this->fetchTable('Articles')->find(), 'owned');
        $articles = $query->orderByAsc('Articles.id')->all()->map($this->fields(...))->toList();

        return $this->report(['method' => $this->method(), 'articles' => $articles]);
    }

    public function view(string $id): Response
    {
        if (!$this->hasIdentity()) {
            return $this->unauthenticated();
        }
        $number = filter_var($id, FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        $article = $number === false || (string)$number !== $id
            ? null
            : $this->fetchTable('Articles')->find()->where(['Articles.id' => $number])->first();
        if ($article === null) {
            return $this->report(['error' => 'Recurso não encontrado'], 404);
        }
        if (!$this->Authorization->can($article, 'viewInAdmin')) {
            return $this->report(['error' => 'Acesso negado'], 403);
        }

        return $this->report(['method' => $this->method(), 'article' => $this->fields($article)]);
    }

    private function hasIdentity(): bool
    {
        return $this->request->getAttribute('identity') !== null
            && (!$this->request->hasHeader('Authorization') || $this->method() === 'basic');
    }

    private function method(): string
    {
        $provider = $this->request->getAttribute('authentication')->getAuthenticationProvider();

        return $provider instanceof HttpBasicAuthenticator ? 'basic' : 'session';
    }

    private function fields(Article $article): array
    {
        return ['id' => (int)$article->id, 'title' => $article->title, 'user_id' => (int)$article->user_id];
    }

    private function unauthenticated(): Response
    {
        return $this->report(['error' => 'Autenticação necessária'], 401)
            ->withHeader('WWW-Authenticate', 'Basic realm="Vereda CMS"');
    }

    private function report(array $data, int $status = 200): Response
    {
        return $this->getResponse()->withType('application/json')->withStatus($status)
            ->withHeader('Cache-Control', 'private, no-store')
            ->withStringBody(json_encode($data, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
    }
}
