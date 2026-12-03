<?php
declare(strict_types=1);

namespace App\Controller;

use App\Model\Table\CategoriesTable;
use Cake\Datasource\Exception\RecordNotFoundException;
use Cake\Event\EventInterface;
use Cake\View\JsonView;
use DomainException;
use UnexpectedValueException;

final class CategoriesController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['index', 'path', 'descendants', 'verify']);
    }

    public function index(): void
    {
        $this->nodes($this->table()->scoped()->orderByAsc('lft'));
    }

    public function path(string $id): void
    {
        $this->branch('path', $id);
    }

    public function descendants(string $id): void
    {
        $this->branch('children', $id);
    }

    public function add(): void
    {
        $name = $this->request->getData('name');
        $name = is_string($name) ? trim($name) : '';
        if ($name === '' || mb_strlen($name) > 100) {
            $this->invalid('name', 'Informe um nome de até 100 caracteres');

            return;
        }
        try {
            $node = $this->table()->addCategory($name, $this->parentID());
            $base = $this->archive() ? '/archive/categories' : '/categories';
            $this->setResponse($this->getResponse()->withHeader('Location', $base . '/' . $node['id'] . '/path'));
            $this->json($node, 201);
        } catch (DomainException $err) {
            $this->invalid('parent_id', $err->getMessage());
        } catch (UnexpectedValueException) {
            $this->conflict();
        }
    }

    public function move(): void
    {
        $id = $this->request->getData('id');
        if (!is_int($id) || $id <= 0) {
            $this->notFound();

            return;
        }
        try {
            $this->json($this->table()->moveCategory($id, $this->parentID(required: true)));
        } catch (DomainException $err) {
            $this->invalid('parent_id', $err->getMessage());
        } catch (RecordNotFoundException) {
            $this->notFound();
        } catch (UnexpectedValueException) {
            $this->conflict();
        }
    }

    public function reorder(): void
    {
        $steps = $this->request->getData('steps', 0);
        if (!is_int($steps)) {
            $this->json(['error' => 'JSON inválido'], 400);

            return;
        }
        $this->change(fn (int $id) => $this->table()->reorderCategory($id, $steps));
    }

    public function remove(): void
    {
        $branch = $this->request->getData('branch', false);
        if (!is_bool($branch)) {
            $this->json(['error' => 'JSON inválido'], 400);

            return;
        }
        $this->change(fn (int $id) => $this->table()->removeCategory($id, $branch));
    }

    public function verify(): void
    {
        $this->json(['valid' => $this->table()->verifyTree()]);
    }

    public function recover(): void
    {
        try {
            $this->json($this->table()->recoverTree());
        } catch (UnexpectedValueException) {
            $this->conflict();
        }
    }

    private function change(callable $work): void
    {
        $id = $this->request->getData('id');
        if (!is_int($id) || $id < 1) {
            $this->notFound();

            return;
        }
        try {
            $this->json($work($id));
        } catch (RecordNotFoundException) {
            $this->notFound();
        } catch (UnexpectedValueException) {
            $this->conflict();
        }
    }

    private function archive(): bool
    {
        return $this->request->getParam('catalog') === 'archive';
    }

    private function table(): CategoriesTable
    {
        return $this->fetchTable($this->archive() ? 'ArchiveCategories' : 'Categories');
    }

    private function parentID(bool $required = false): ?int
    {
        $data = (array)$this->request->getData();
        if ($required && !array_key_exists('parent_id', $data)) {
            throw new DomainException('Informe o pai ou null');
        }
        $id = $data['parent_id'] ?? null;
        if ($id !== null && (!is_int($id) || $id < 1)) {
            throw new DomainException('Informe um ID positivo ou null');
        }

        return $id;
    }

    private function branch(string $finder, string $id): void
    {
        $table = $this->table();
        if (!ctype_digit($id) || !$table->scoped()->where(['id' => (int)$id])->count()) {
            $this->notFound();

            return;
        }
        $this->nodes($table->find($finder, for: (int)$id));
    }

    private function nodes(iterable $rows): void
    {
        $nodes = [];
        foreach ($rows as $node) {
            $nodes[] = ['id' => (int)$node->id, 'parent_id' => $node->parent_id, 'name' => $node->name];
        }
        $this->json($nodes);
    }

    private function invalid(string $field, string $message): void
    {
        $this->json(['errors' => [$field => ['tree' => $message]]], 422);
    }

    private function notFound(): void
    {
        $this->json(['error' => 'Recurso não encontrado'], 404);
    }

    private function conflict(): void
    {
        $this->json(['error' => 'Conflito com os registros existentes'], 409);
    }

    private function json(array $data, int $status = 200): void
    {
        $this->setResponse($this->getResponse()->withStatus($status));
        $this->set('result', $data);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
