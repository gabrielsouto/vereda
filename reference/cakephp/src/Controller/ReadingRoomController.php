<?php
declare(strict_types=1);

namespace App\Controller;

final class ReadingRoomController extends AppController
{
    public function initialize(): void
    {
        parent::initialize();
        $this->Authentication->allowUnauthenticated(['index', 'notebook']);
        $this->viewBuilder()->setLayout('reading_room');
    }

    public function index(): void
    {
        $this->set('heading', 'Leitura & pesquisa');
    }

    public function notebook(): void
    {
        $this->viewBuilder()->setTheme('Caderno');
        $this->set('heading', 'Notas <em>em revisão</em>');
    }
}
