<?php
declare(strict_types=1);

namespace App\Controller\Component;

use Cake\Controller\Component;
use Cake\Event\EventInterface;

final class JournalTraceComponent extends Component
{
    public function beforeFilter(EventInterface $event): void
    {
        $this->record('beforeFilter');
        $controller = $this->getController();
        if ($controller->getRequest()->getQuery('closed') === '1') {
            $event->setResult($controller->getResponse()->withStatus(403)
                ->withType('text/plain')->withStringBody("Página indisponível\n"));
            $event->stopPropagation();
        }
    }

    public function startup(EventInterface $event): void
    {
        $this->record('startup');
    }

    public function beforeRender(EventInterface $event): void
    {
        $this->record('beforeRender');
    }

    public function afterFilter(EventInterface $event): void
    {
        $this->record('afterFilter');
    }

    public function record(string $stage): void
    {
        $controller = $this->getController();
        $response = $controller->getResponse();
        $trace = $response->getHeaderLine('X-Controller-Trace');
        $controller->setResponse($response->withHeader('X-Controller-Trace', $trace === '' ? $stage : $trace . ',' . $stage));
    }
}
