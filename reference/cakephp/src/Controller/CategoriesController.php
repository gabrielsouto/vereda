<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Datasource\Exception\RecordNotFoundException;
use Cake\Event\EventInterface;
use Cake\View\JsonView;
use DomainException;

final class CategoriesController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['index', 'path', 'descendants']);
    }

    public function index(): void
    {
        $this->nodes($this->fetchTable('Categories')->find()->orderByAsc('lft'));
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
            $node = $this->fetchTable('Categories')->addCategory($name, $this->parentID());
            $this->setResponse($this->getResponse()->withHeader('Location', '/categories/' . $node['id'] . '/path'));
            $this->json($node, 201);
        } catch (DomainException $err) {
            $this->invalid('parent_id', $err->getMessage());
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
            $this->json($this->fetchTable('Categories')->moveCategory($id, $this->parentID(required: true)));
        } catch (DomainException $err) {
            $this->invalid('parent_id', $err->getMessage());
        } catch (RecordNotFoundException) {
            $this->notFound();
        }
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
        $table = $this->fetchTable('Categories');
        if (!ctype_digit($id) || !$table->exists(['id' => (int)$id])) {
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

    private function json(array $data, int $status = 200): void
    {
        $this->setResponse($this->getResponse()->withStatus($status));
        $this->set('result', $data);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
