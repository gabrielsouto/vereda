<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Datasource\EntityInterface;
use Cake\Datasource\Exception\RecordNotFoundException;
use Cake\View\JsonView;
use DomainException;

final class EditorialNotesController extends AppController
{
    public function view(string $raw): void
    {
        if (!preg_match('/^\+?[0-9]+\z/', $raw) || (int)$raw < 1 || (int)$raw > 2147483647) {
            $this->json(['error' => 'Recurso não encontrado'], 404);

            return;
        }
        $this->apply(fn () => $this->fetchTable('EditorialNotes')->getOwned((int)$raw, $this->actor()));
    }

    public function add(): void
    {
        $payload = $this->payload();
        if ($payload !== null) {
            $this->apply(fn () => $this->fetchTable('EditorialNotes')->addNote($this->actor(), $payload));
        }
    }

    public function edit(): void
    {
        $payload = $this->payload();
        if ($payload !== null) {
            $this->apply(fn () => $this->fetchTable('EditorialNotes')->editNote(
                (int)$this->request->getData('id'), $this->actor(), (int)$this->request->getData('owner_id'), $payload,
            ));
        }
    }

    public function touch(): void
    {
        $this->apply(fn () => $this->fetchTable('EditorialNotes')->reviewNote((int)$this->request->getData('id'), $this->actor()));
    }

    public function delete(): void
    {
        $id = (int)$this->request->getData('id');
        $this->apply(function () use ($id): array {
            $this->fetchTable('EditorialNotes')->removeNote($id, $this->actor());

            return ['id' => $id];
        });
    }

    private function apply(callable $work): void
    {
        try {
            $result = $work();
            $this->json($result instanceof EntityInterface ? $this->serializeNote($result) : $result);
        } catch (RecordNotFoundException) {
            $this->json(['error' => 'Recurso não encontrado'], 404);
        } catch (DomainException) {
            $this->json(['error' => 'Acesso negado'], 403);
        }
    }

    private function actor(): int
    {
        return (int)$this->Authentication->getIdentity()->getIdentifier();
    }

    private function payload(): ?array
    {
        $subject = $this->request->getData('subject', '');
        $state = $this->request->getData('state', '');
        $priority = $this->request->getData('priority', false);
        $owner = $this->request->getData('owner_id', 0);
        if (!is_string($subject) || !is_string($state) || !is_bool($priority) || !is_int($owner)) {
            $this->json(['error' => 'JSON inválido'], 400);

            return null;
        }
        $subject = trim($subject);
        if ($subject === '' || strlen($subject) > 160 || !in_array($state, ['open', 'closed'], true) || $owner < 0 || $owner > 2147483647) {
            $this->json(['errors' => ['note' => ['format' => 'Dados da nota editorial inválidos']]], 422);

            return null;
        }

        return compact('subject', 'state', 'priority');
    }

    private function serializeNote(EntityInterface $note): array
    {
        $out = $note->extract(['id', 'user_id', 'subject', 'state', 'priority']);
        foreach (['recorded_at', 'revised_at', 'reviewed_at'] as $field) {
            $out[$field] = $note->get($field)?->format('Y-m-d\TH:i:s\Z');
        }

        return $out;
    }

    private function json(array $data, int $status = 200): void
    {
        $this->setResponse($this->getResponse()->withStatus($status));
        $this->set('result', $data);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
