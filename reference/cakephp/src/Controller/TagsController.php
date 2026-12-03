<?php
declare(strict_types=1);

namespace App\Controller;

/**
 * Tags Controller
 *
 * @property \App\Model\Table\TagsTable $Tags
 */
class TagsController extends AppController
{
    /**
     * Ajuste depois do bake: listar e ver tags não exige login.
     */
    public function beforeFilter(\Cake\Event\EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['index', 'view', 'resourceView']);
    }

    public function resourceView(string $id): void
    {
        $articleId = $this->request->getParam('article_id');
        $builder = $this->viewBuilder()->setClassName(\Cake\View\JsonView::class);
        $tag = ctype_digit((string)$articleId)
            ? $this->Tags->find()->select(['Tags.id', 'Tags.title'])
                ->where(['Tags.id' => (int)$id])
                ->matching('Articles', fn ($query) => $query->where(['Articles.id' => (int)$articleId]))->first()
            : null;
        if ($tag === null) {
            $this->setResponse($this->getResponse()->withStatus(404));
            $this->set('tag', ['error' => 'Recurso não encontrado']);
        } else {
            $this->set('tag', ['id' => (int)$tag->id, 'title' => $tag->title]);
        }
        $builder->setOption('serialize', 'tag');
    }

    /**
     * Index method
     *
     * @return \Cake\Http\Response|null|void Renders view
     */
    public function index()
    {
        $query = $this->Tags->find();
        $tags = $this->paginate($query);

        $this->set(compact('tags'));
    }

    /**
     * View method
     *
     * @param string|null $id Tag id.
     * @return \Cake\Http\Response|null|void Renders view
     * @throws \Cake\Datasource\Exception\RecordNotFoundException When record not found.
     */
    public function view($id = null)
    {
        $tag = $this->Tags->get($id, contain: ['Articles']);
        $this->set(compact('tag'));
    }

    /**
     * Add method
     *
     * @return \Cake\Http\Response|null|void Redirects on successful add, renders view otherwise.
     */
    public function add()
    {
        $tag = $this->Tags->newEmptyEntity();
        if ($this->request->is('post')) {
            $tag = $this->Tags->patchEntity($tag, $this->request->getData());
            if ($this->Tags->save($tag)) {
                $this->Flash->success(__('Registro salvo.'));

                return $this->redirect(['action' => 'index']);
            }
            $this->Flash->error(__('Não foi possível salvar o registro.'));
        }
        $articles = $this->Tags->Articles->find('list', limit: 200)->all();
        $this->set(compact('tag', 'articles'));
    }

    /**
     * Edit method
     *
     * @param string|null $id Tag id.
     * @return \Cake\Http\Response|null|void Redirects on successful edit, renders view otherwise.
     * @throws \Cake\Datasource\Exception\RecordNotFoundException When record not found.
     */
    public function edit($id = null)
    {
        $tag = $this->Tags->get($id, contain: ['Articles']);
        if ($this->request->is(['patch', 'post', 'put'])) {
            $tag = $this->Tags->patchEntity($tag, $this->request->getData());
            if ($this->Tags->save($tag)) {
                $this->Flash->success(__('Registro salvo.'));

                return $this->redirect(['action' => 'index']);
            }
            $this->Flash->error(__('Não foi possível salvar o registro.'));
        }
        $articles = $this->Tags->Articles->find('list', limit: 200)->all();
        $this->set(compact('tag', 'articles'));
    }

    /**
     * Delete method
     *
     * @param string|null $id Tag id.
     * @return \Cake\Http\Response|null Redirects to index.
     * @throws \Cake\Datasource\Exception\RecordNotFoundException When record not found.
     */
    public function delete($id = null)
    {
        $this->request->allowMethod(['post', 'delete']);
        $tag = $this->Tags->get($id);
        if ($this->Tags->delete($tag)) {
            $this->Flash->success(__('Registro excluído.'));
        } else {
            $this->Flash->error(__('Não foi possível excluir o registro.'));
        }

        return $this->redirect(['action' => 'index']);
    }
}
