<?php
declare(strict_types=1);

namespace App\Controller\Admin;

use App\Controller\AppController;
use Cake\Http\Response;
use Cake\View\JsonView;

final class ArticlesController extends AppController
{
    private const FIELDS = ['Articles.id', 'Articles.title', 'Articles.slug', 'Articles.user_id', 'Users.id', 'Users.email'];

    public function viewClasses(): array
    {
        return [JsonView::class];
    }

    public function home(): Response
    {
        return $this->redirect(['_name' => 'admin:articles:index']);
    }

    public function index(): void
    {
        $identity = $this->request->getAttribute('identity');
        $articles = $this->fetchTable('Articles')->find('ownedBy', email: $identity->get('email'))
            ->contain(['Users'])->select(self::FIELDS)->orderByAsc('Articles.id')->all();
        $this->set('articles', $articles);
        $this->viewBuilder()->setOption('serialize', ['articles']);
    }

    public function view(string $slug): void
    {
        $article = $this->fetchTable('Articles')->findBySlug($slug)
            ->contain(['Users', 'Tags'])->select(self::FIELDS)->first();
        if ($article === null) {
            $this->setResponse($this->getResponse()->withStatus(404));
            $this->set('error', 'Recurso não encontrado');
            $this->viewBuilder()->setOption('serialize', ['error']);
            $this->render('/Error/not_found');

            return;
        }
        $this->Authorization->authorize($article, 'viewInAdmin');
        $this->set('article', $article);
        $this->viewBuilder()->setOption('serialize', 'article');
    }
}
