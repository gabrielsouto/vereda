<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;
use DomainException;

final class CategoriesTable extends Table
{
    public function initialize(array $config): void
    {
        parent::initialize($config);
        $this->addBehavior('Tree');
    }

    public function addCategory(string $name, ?int $parent): array
    {
        return $this->writeTree(function () use ($name, $parent): array {
            $this->checkParent($parent);
            $node = $this->newEmptyEntity();
            $node->set('name', $name);
            $node->set('parent_id', $parent);
            $this->saveOrFail($node, ['atomic' => false]);

            return ['id' => (int)$node->id, 'parent_id' => $parent, 'name' => $name];
        });
    }

    public function moveCategory(int $id, ?int $parent): array
    {
        return $this->writeTree(function () use ($id, $parent): array {
            $node = $this->get($id);
            $newParent = $this->checkParent($parent);
            if ($newParent && $newParent->lft >= $node->lft && $newParent->rght <= $node->rght) {
                throw new DomainException('A mudança criaria um ciclo');
            }
            $node->set('parent_id', $parent);
            $this->saveOrFail($node, ['atomic' => false]);

            return ['id' => $id, 'parent_id' => $parent];
        });
    }

    private function checkParent(?int $id): ?\Cake\Datasource\EntityInterface
    {
        if ($id === null) {
            return null;
        }
        return $this->find()->where(['id' => $id])->first() ?? throw new DomainException('Pai inexistente');
    }

    private function writeTree(callable $write): array
    {
        return $this->getConnection()->transactional(function ($connection) use ($write): array {
            $connection->execute("UPDATE tree_locks SET token = 1 - token WHERE name = 'categories'");

            return $write();
        });
    }
}
