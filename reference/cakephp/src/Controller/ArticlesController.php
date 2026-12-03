<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Event\EventInterface;
use Cake\Http\Exception\NotFoundException;
use Cake\Http\Response;
use Cake\Routing\Router;
use Cake\View\JsonView;

class ArticlesController extends AppController
{
    // slug entra na consulta para os links HTML e fica fora do JSON por $_hidden na Entity.
    private const FIELDS = [
        'Articles.id', 'Articles.title', 'Articles.slug', 'Articles.user_id',
        'Articles.created', 'Articles.modified', 'Users.id', 'Users.email',
    ];

    // Subconjunto de pagingParams() publicado no JSON, igual ao orm.Paging da versão Go.
    private const PAGING = [
        'count', 'totalCount', 'perPage', 'pageCount', 'currentPage',
        'requestedPage', 'start', 'end', 'hasPrevPage', 'hasNextPage',
    ];

    protected array $paginate = ['limit' => 20, 'maxLimit' => 100];

    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        // A leitura é aberta; criar, editar e excluir exigem login.
        $this->Authentication->allowUnauthenticated(['index', 'view', 'tags', 'resourceIndex', 'resourceView', 'resourceOptions']);
    }

    /**
     * Accept: application/json escolhe JsonView; os demais pedidos recebem o
     * template HTML da action dentro do layout.
     */
    public function viewClasses(): array
    {
        return [JsonView::class];
    }

    public function index(): void
    {
        $query = $this->Articles->find();
        $tag = $this->request->getQuery('tag');
        if (is_string($tag)) {
            $query->find('tagged', tags: $tag === '' ? [] : [$tag]);
        }
        $author = $this->request->getQuery('author');
        if (is_string($author)) {
            $query->find('ownedBy', email: $author);
        }
        $query->contain(['Users'])
            ->select(self::FIELDS)
            ->orderBy(['Articles.id' => 'ASC']);

        try {
            $articles = $this->paginate($query);
        } catch (NotFoundException) {
            // Página além da última: o Cake lança NotFoundException.
            $this->notFound();

            return;
        }

        $this->set('articles', $articles);
        $this->set('paging', array_intersect_key($articles->pagingParams(), array_flip(self::PAGING)));
        $this->viewBuilder()->setOption('serialize', ['articles', 'paging']);
    }

    /**
     * A action tags() do tutorial: /articles/tagged/go/feira.
     */
    public function tags(string ...$tags): void
    {
        $articles = $this->Articles->find('tagged', tags: $tags)
            ->contain(['Users', 'Tags'])
            ->select(self::FIELDS)
            ->orderBy(['Articles.id' => 'ASC'])
            ->all();
        $this->set(compact('articles', 'tags'));
        $this->viewBuilder()->setOption('serialize', ['articles', 'tags']);
    }

    public function resourceIndex(): void
    {
        $this->viewBuilder()->setClassName(JsonView::class);
        $this->index();
        $articles = $this->viewBuilder()->getVars()['articles'] ?? null;
        if ($articles !== null) {
            $list = Router::url(['_name' => 'api:articles:index', '?' => $this->request->getQueryParams()]);
            $links = ["<$list>; rel=\"self\""];
            foreach ($articles as $article) {
                $item = Router::url(['_name' => 'api:articles:view', 'id' => $article->id]);
                $links[] = "<$item>; rel=\"item\"";
                break;
            }
            $this->setResponse($this->getResponse()->withHeader('Link', $links));
        }
    }

    public function resourceView(string $id): void
    {
        $this->viewBuilder()->setClassName(JsonView::class);
        $article = $this->Articles->find()->where(['Articles.id' => (int)$id])
            ->contain(['Users', 'Tags'])->select(self::FIELDS)->first();
        if ($article === null) {
            $this->notFound();

            return;
        }
        $this->set('article', $article);
        $this->viewBuilder()->setOption('serialize', 'article');
    }

    public function resourceOptions(): Response
    {
        return $this->getResponse()->withStatus(405)->withHeader('Allow', 'GET, HEAD');
    }

    public function view(string $slug): void
    {
        $article = $this->Articles->findBySlug($slug)
            ->contain(['Users', 'Tags'])
            ->select(self::FIELDS)
            ->first();

        if ($article === null) {
            $this->notFound();

            return;
        }
        $this->set('article', $article);
        $this->viewBuilder()->setOption('serialize', 'article');
    }

    /**
     * POST /articles com corpo JSON é a API: 201 ou 422 em JSON.
     * GET e POST em /articles/add são o formulário do tutorial: Flash e redirect.
     */
    public function add(): ?Response
    {
        $article = $this->Articles->newEmptyEntity();
        $api = $this->isJsonBody();
        if ($api) {
            $this->viewBuilder()->setClassName(JsonView::class);
        }

        if ($this->request->is('post')) {
            $article = $this->Articles->patchEntity($article, $this->request->getData());
            // O autor é o usuário logado, como no capítulo de autenticação do tutorial.
            $article->user_id = $this->request->getAttribute('identity')->getIdentifier();
            if ($this->Articles->save($article)) {
                if (!$api) {
                    $this->Flash->success('Artigo salvo.');

                    return $this->redirect(['action' => 'index']);
                }
                // Relê com o autor, na mesma forma de view().
                $saved = $this->Articles->findBySlug($article->slug)
                    ->contain(['Users', 'Tags'])
                    ->select(self::FIELDS)
                    ->firstOrFail();
                $this->setResponse($this->getResponse()
                    ->withStatus(201)
                    ->withLocation('/articles/' . rawurlencode($article->slug)));
                $this->set('article', $saved);
                $this->viewBuilder()->setOption('serialize', 'article');

                return null;
            }
            if ($api) {
                $this->setResponse($this->getResponse()->withStatus(422));
                $this->set('errors', $article->getErrors());
                $this->viewBuilder()->setOption('serialize', ['errors']);

                return null;
            }
            $this->Flash->error('Não foi possível salvar o artigo.');
        }

        $this->set(compact('article'));

        return null;
    }

    /**
     * O edit() do tutorial: o slug não muda na edição.
     */
    public function edit(string $slug): ?Response
    {
        $article = $this->Articles->findBySlug($slug)->contain(['Tags'])->firstOrFail();
        // A ArticlePolicy: só o autor edita (ForbiddenException, 403, para os outros).
        $this->Authorization->authorize($article);
        if ($this->request->is(['post', 'put'])) {
            $this->Articles->patchEntity($article, $this->request->getData());
            if ($this->Articles->save($article)) {
                $this->Flash->success('Artigo atualizado.');

                return $this->redirect(['action' => 'index']);
            }
            $this->Flash->error('Não foi possível atualizar o artigo.');
        }

        $this->set(compact('article'));

        return null;
    }

    /**
     * O delete() do tutorial: só POST ou DELETE, Flash e volta para a lista.
     */
    public function delete(string $slug): ?Response
    {
        $this->request->allowMethod(['post', 'delete']);
        $article = $this->Articles->findBySlug($slug)->firstOrFail();
        $this->Authorization->authorize($article);
        if ($this->Articles->delete($article)) {
            $this->Flash->success('O artigo ' . $article->title . ' foi excluído.');
        }

        return $this->redirect(['action' => 'index']);
    }

    private function isJsonBody(): bool
    {
        return str_starts_with(strtolower($this->request->getHeaderLine('Content-Type')), 'application/json');
    }

    /**
     * 404 em JSON ({"error": ...}) ou HTML (templates/Error/not_found.php).
     */
    private function notFound(): void
    {
        $this->setResponse($this->getResponse()->withStatus(404));
        $this->set('error', 'Recurso não encontrado');
        $this->viewBuilder()->setOption('serialize', ['error']);
        $this->render('/Error/not_found');
    }
}
