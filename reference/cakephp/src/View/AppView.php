<?php
declare(strict_types=1);

namespace App\View;

use Cake\View\View;

class AppView extends View
{
    public function initialize(): void
    {
        // O layout mostra quem está logado com $this->Identity.
        $this->loadHelper('Authentication.Identity');
    }
}
