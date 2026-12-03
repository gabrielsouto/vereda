<?php
declare(strict_types=1);

namespace App\Controller;

use App\Middleware\CorrelatedErrorMiddleware;
use Cake\Event\EventInterface;
use Cake\Http\Exception\ConflictException;
use Cake\Http\Exception\NotFoundException;
use Cake\View\JsonView;
use RuntimeException;

final class DiagnosticsController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        if (env('VEREDA_HTTP_DIAGNOSTICS') !== '1') {
            throw new NotFoundException();
        }
        $this->Authentication->allowUnauthenticated(['index', 'secure']);
    }

    public function index(string $scenario): void
    {
        $this->request->allowMethod(['get']);
        switch ($scenario) {
            case 'domain':
                throw new ConflictException('estado interno: revisão editorial encerrada');
            case 'panic':
                throw new RuntimeException('detalhe privado do diagnóstico');
            case 'ok':
                if (CorrelatedErrorMiddleware::wantsJson($this->request)) {
                    $this->json('Diagnóstico HTTP');

                    return;
                }
                $this->viewBuilder()->setTemplate('index');

                return;
            default:
                throw new NotFoundException();
        }
    }

    public function secure(): void
    {
        $this->json(['status' => 'ok']);
    }

    private function json(mixed $result): void
    {
        $this->set('result', $result);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
