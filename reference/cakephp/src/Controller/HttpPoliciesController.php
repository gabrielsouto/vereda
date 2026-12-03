<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Event\EventInterface;
use Cake\Http\Response;

final class HttpPoliciesController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['status']);
    }

    public function status(): Response
    {
        $this->request->allowMethod(['get', 'head', 'options']);
        if ($this->request->is('options')) {
            return $this->getResponse()->withStatus(204);
        }

        return $this->json(['scope' => $this->request->getParam('scope')]);
    }

    public function upload(): Response
    {
        $this->request->allowMethod(['post']);
        if ($this->request->getHeaderLine('X-CSRF-Token') === '') {
            return $this->getResponse()->withStatus(403);
        }
        if (strtolower(trim(explode(';', $this->request->getHeaderLine('Content-Type'), 2)[0])) !== 'multipart/form-data') {
            return $this->getResponse()->withStatus(415);
        }
        $file = $this->request->getUploadedFile('attachment');
        if (
            (int)$this->request->getHeaderLine('Content-Length') > 128 * 1024 ||
            ($file && in_array($file->getError(), [UPLOAD_ERR_INI_SIZE, UPLOAD_ERR_FORM_SIZE], true)) ||
            ($file && $file->getSize() > 64 * 1024) || count($this->request->getUploadedFiles(), COUNT_RECURSIVE) > 1
        ) {
            return $this->getResponse()->withStatus(413)->withType('text/plain')->withStringBody("Limite de upload excedido\n");
        }
        if ($file === null || $file->getError() !== UPLOAD_ERR_OK) {
            return $this->json(['errors' => ['attachment' => ['_required' => 'Informe o arquivo']]], 422);
        }
        $hash = hash_init('sha256');
        $stream = $file->getStream();
        try {
            while (!$stream->eof()) {
                hash_update($hash, $stream->read(8192));
            }
        } finally {
            $stream->close();
        }

        return $this->json([
            'filename' => basename(str_replace('\\', '/', $file->getClientFilename() ?? '')),
            'bytes' => $file->getSize(),
            'sha256' => hash_final($hash),
        ]);
    }

    private function json(array $body, int $status = 200): Response
    {
        return $this->getResponse()->withStatus($status)->withType('application/json')
            ->withStringBody(json_encode($body, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
    }
}
