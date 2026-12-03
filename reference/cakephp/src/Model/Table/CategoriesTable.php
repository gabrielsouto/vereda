<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\Datasource\EntityInterface;
use Cake\ORM\Query\SelectQuery;
use Cake\ORM\Table;
use DomainException;
use RuntimeException;
use UnexpectedValueException;

class CategoriesTable extends Table
{
    protected const SCOPE = 'main';
    protected const LOCK = 'categories';

    public function initialize(array $config): void
    {
        parent::initialize($config);
        $this->setTable('categories');
        $this->addBehavior('Tree', ['scope' => ['tree_key' => static::SCOPE]]);
    }

    public function scoped(): SelectQuery
    {
        return $this->find()->where(['tree_key' => static::SCOPE]);
    }

    private function node(int $id): EntityInterface
    {
        return $this->scoped()->where(['id' => $id])->firstOrFail();
    }

    public function addCategory(string $name, ?int $parent): array
    {
        return $this->writeTree(function () use ($name, $parent): array {
            $this->requireValid();
            $this->checkParent($parent);
            $node = $this->newEmptyEntity();
            $node->set('name', $name);
            $node->set('parent_id', $parent);
            $node->set('tree_key', static::SCOPE);
            $this->saveOrFail($node, ['atomic' => false]);

            return ['id' => (int)$node->id, 'parent_id' => $parent, 'name' => $name];
        });
    }

    public function moveCategory(int $id, ?int $parent): array
    {
        return $this->writeTree(function () use ($id, $parent): array {
            $node = $this->node($id);
            $this->requireValid();
            $newParent = $this->checkParent($parent);
            if ($newParent && $newParent->lft >= $node->lft && $newParent->rght <= $node->rght) {
                throw new DomainException('A mudança criaria um ciclo');
            }
            $node->set('parent_id', $parent);
            $this->saveOrFail($node, ['atomic' => false]);

            return ['id' => $id, 'parent_id' => $parent];
        });
    }

    public function reorderCategory(int $id, int $steps): array
    {
        return $this->writeTree(function () use ($id, $steps): array {
            $node = $this->node($id);
            $this->requireValid();
            $tree = $this->getBehavior('Tree');
            $steps = max(-2147483647, min($steps, 2147483647));
            if ($steps < 0) {
                $tree->moveUp($node, -$steps);
            } elseif ($steps > 0) {
                $tree->moveDown($node, $steps);
            }

            return ['id' => $id];
        });
    }

    public function removeCategory(int $id, bool $branch): array
    {
        return $this->writeTree(function () use ($id, $branch): array {
            $node = $this->node($id);
            $this->requireValid();
            if ($branch) {
                // Exclua folhas primeiro para respeitar a FK autorreferente.
                $children = $this->find('children', for: $id)->select(['id'])
                    ->orderBy(['lft' => 'DESC'], true)->all()->extract('id')->toList();
                foreach ($children as $child) {
                    $this->deleteOrFail($this->node((int)$child), ['atomic' => false]);
                }
            } elseif (!$this->getBehavior('Tree')->removeFromTree($node)) {
                throw new RuntimeException('Falha ao promover filhos');
            }
            $this->deleteOrFail($this->node($id), ['atomic' => false]);

            return ['id' => $id];
        });
    }

    public function verifyTree(): bool
    {
        $stack = [];
        $edge = 1;
        foreach ($this->scoped()->select(['id', 'parent_id', 'lft', 'rght'])->orderByAsc('lft')->disableHydration() as $row) {
            while ($stack && end($stack)['rght'] < $row['lft']) {
                if (array_pop($stack)['rght'] !== $edge++) {
                    return false;
                }
            }
            $parent = $stack ? end($stack) : null;
            if ($row['lft'] !== $edge++ || $row['rght'] <= $row['lft'] ||
                $row['parent_id'] !== ($parent['id'] ?? null) || ($parent && $row['rght'] >= $parent['rght'])
            ) {
                return false;
            }
            $stack[] = $row;
        }
        while ($stack) {
            if (array_pop($stack)['rght'] !== $edge++) {
                return false;
            }
        }

        return true;
    }

    public function recoverTree(): array
    {
        return $this->writeTree(function (): array {
            $children = [];
            $total = 0;
            foreach ($this->scoped()->select(['id', 'parent_id'])->disableHydration() as $row) {
                $children[$row['parent_id'] ?? 0][] = $row['id'];
                $total++;
            }
            $queue = $children[0] ?? [];
            for ($i = 0; $i < count($queue); $i++) {
                foreach ($children[$queue[$i]] ?? [] as $id) {
                    $queue[] = $id;
                }
            }
            if (count($queue) !== $total) {
                throw new UnexpectedValueException('Relações de pai inválidas');
            }
            $this->getBehavior('Tree')->recover();

            return ['valid' => true];
        });
    }

    private function requireValid(): void
    {
        if (!$this->verifyTree()) {
            throw new UnexpectedValueException('Estrutura da árvore inválida');
        }
    }

    private function checkParent(?int $id): ?\Cake\Datasource\EntityInterface
    {
        if ($id === null) {
            return null;
        }
        return $this->scoped()->where(['id' => $id])->first() ?? throw new DomainException('Pai inexistente');
    }

    private function writeTree(callable $write): array
    {
        return $this->getConnection()->transactional(function ($connection) use ($write): array {
            $result = $connection->execute('UPDATE tree_locks SET token = 1 - token WHERE name = :name', ['name' => static::LOCK]);
            if ($result->rowCount() !== 1) {
                throw new RuntimeException('A árvore exige uma linha de bloqueio');
            }

            return $write();
        });
    }
}
