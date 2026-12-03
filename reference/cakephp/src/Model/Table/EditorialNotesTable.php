<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\Database\Connection;
use Cake\Datasource\EntityInterface;
use Cake\ORM\Table;
use DateTimeImmutable;
use DomainException;

final class EditorialNotesTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('editorial_notes');
        $this->belongsTo('Users')->setForeignKey('user_id');
        $this->addBehavior('Timestamp', ['events' => [
            'Model.beforeSave' => ['recorded_at' => 'new', 'revised_at' => 'always'],
            'Editorial.review' => ['reviewed_at' => 'existing'],
        ]]);
        $this->addBehavior('CounterCache', ['Users' => [
            'editorial_total',
            'editorial_open' => ['conditions' => ['state' => 'open']],
            'editorial_priority' => ['conditions' => ['state' => 'open', 'priority' => true]],
        ]]);
    }

    public function getOwned(int $id, int $actor): EntityInterface
    {
        $note = $this->get($id);
        if ($note->user_id !== $actor) {
            throw new DomainException('Acesso negado');
        }

        return $note;
    }

    public function addNote(int $actor, array $payload): EntityInterface
    {
        return $this->getConnection()->transactional(function (Connection $db) use ($actor, $payload): EntityInterface {
            $this->lockOwners($db, $actor);
            $note = $this->newEmptyEntity()->set(['user_id' => $actor] + $payload, ['guard' => false]);
            $this->freezeTimestamp();

            return $this->saveOrFail($note, ['atomic' => false]);
        });
    }

    public function editNote(int $id, int $actor, int $ownerId, array $payload): EntityInterface
    {
        return $this->changeOwned($id, $actor, function (Connection $db, EntityInterface $note) use ($ownerId, $payload): EntityInterface {
            $previous = $note->user_id;
            $note->set(['user_id' => $ownerId ?: $previous] + $payload, ['guard' => false]);
            if ($note->isDirty()) {
                $this->lockOwners($db, $previous, $note->user_id);
                $this->freezeTimestamp();
                $this->saveOrFail($note, ['atomic' => false]);
            }

            return $note;
        });
    }

    public function reviewNote(int $id, int $actor): EntityInterface
    {
        return $this->changeOwned($id, $actor, function (Connection $db, EntityInterface $note): EntityInterface {
            $this->freezeTimestamp();
            $this->getBehavior('Timestamp')->touch($note, 'Editorial.review');
            $this->updateAll(['reviewed_at' => $note->reviewed_at], ['id' => $note->id]);

            return $note;
        });
    }

    public function removeNote(int $id, int $actor): void
    {
        $this->changeOwned($id, $actor, function (Connection $db, EntityInterface $note): EntityInterface {
            $this->lockOwners($db, $note->user_id);
            $this->deleteOrFail($note, ['atomic' => false]);

            return $note;
        });
    }

    private function changeOwned(int $id, int $actor, callable $write): EntityInterface
    {
        return $this->getConnection()->transactional(function (Connection $db) use ($id, $actor, $write): EntityInterface {
            $db->execute('UPDATE editorial_notes SET subject = subject WHERE id = :id', ['id' => $id], ['id' => 'integer']);

            return $write($db, $this->getOwned($id, $actor));
        });
    }

    private function lockOwners(Connection $db, int ...$ids): void
    {
        sort($ids);
        foreach (array_unique($ids) as $id) {
            $db->execute('UPDATE users SET editorial_total = editorial_total WHERE id = :id', ['id' => $id], ['id' => 'integer']);
        }
    }

    private function freezeTimestamp(): void
    {
        $this->getBehavior('Timestamp')->timestamp(new DateTimeImmutable(gmdate('Y-m-d\TH:i:s\Z')));
    }
}
