<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Event\EventInterface;
use Cake\Http\Exception\NotFoundException;

final class JournalController extends AppController
{
    private const PAGES = [
        'sobre' => ['Sobre o jornal', 'O jornal reúne as pautas e as notas da redação.', 'jornal-sobre-v1'],
        'criterios' => ['Critérios editoriais', 'As pautas passam por revisão antes da publicação.', 'jornal-criterios-v1'],
    ];

    public function initialize(): void
    {
        parent::initialize();
        $this->loadComponent('JournalTrace');
        $this->loadComponent('CheckHttpCache');
        $this->getEventManager()->on('Controller.beforeRender', ['priority' => 20], function (): void {
            $this->JournalTrace->record('render');
        });
    }

    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['display', 'preview']);
    }

    public function display(string $page): void
    {
        $this->JournalTrace->record('action:display');
        $this->page($page);
    }

    public function preview(string $page): void
    {
        $this->JournalTrace->record('action:preview');
        $this->page($page);
    }

    private function page(string $page): void
    {
        if (!isset(self::PAGES[$page])) {
            throw new NotFoundException();
        }
        [$title, $text, $etag] = self::PAGES[$page];
        $this->set(compact('title', 'text'));
        $this->viewBuilder()->setTemplate('page')->setLayout('journal');
        $request = $this->getRequest();
        if ($request->hasHeader('If-None-Match')) {
            // O validador de entidade tem precedência sobre a data na revalidação HTTP.
            $this->setRequest($request->withoutHeader('If-Modified-Since'));
        }
        $this->setResponse($this->getResponse()
            ->withHeader('Cache-Control', 'public, no-cache')
            ->withEtag($etag)
            ->withModified('2025-07-09T12:00:00Z'));
    }
}
