<?php
declare(strict_types=1);

namespace App\Controller;

use App\Form\ContactForm;
use App\Form\FieldErrors;
use Cake\Event\EventInterface;
use Cake\View\JsonView;
use stdClass;

final class ContactsController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['index']);
    }

    public function index(): void
    {
        $contact = new ContactForm();
        $this->set('contact', $contact);
        if ($this->request->is('post')) {
            $media = strtolower(trim(explode(';', $this->request->getHeaderLine('Content-Type'), 2)[0]));
            if ($media === 'application/json') {
                $this->submitJson($contact);

                return;
            }
            if ($media !== 'application/x-www-form-urlencoded') {
                $this->setResponse($this->getResponse()->withStatus(415));

                return;
            }
            $data = $this->request->getData();
            if (!$contact->execute($data)) {
                // FormHelper reapresenta apenas os valores escalares dos controles.
                $sender = is_array($data['sender'] ?? null) ? $data['sender'] : [];
                $contact->setData([
                    'sender' => array_filter($sender, 'is_string'),
                    'message' => is_string($data['message'] ?? null) ? $data['message'] : '',
                ]);
                $this->setResponse($this->getResponse()->withStatus(422));
            }
        }
    }

    private function submitJson(ContactForm $contact): void
    {
        $body = (string)$this->request->getBody();
        $raw = json_decode($body);
        if (!$raw instanceof stdClass && trim($body) !== 'null') {
            $this->json(['error' => 'JSON inválido'], 400);

            return;
        }
        $data = (array)$raw;
        $sender = $data['sender'] ?? null;
        if ($sender instanceof stdClass) {
            $data['sender'] = (array)$sender;
        } elseif (is_array($sender)) {
            // Preserva a distinção entre lista JSON e objeto do formulário.
            $data['sender'] = (object)$sender;
        }
        if (!$contact->execute($data)) {
            $this->json(['errors' => FieldErrors::paths($contact->getErrors())], 422);

            return;
        }
        $this->json($contact->receipt());
    }

    private function json(array $result, int $status = 200): void
    {
        $this->setResponse($this->getResponse()->withStatus($status));
        $this->set('result', $result);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
