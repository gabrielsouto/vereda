<?php
declare(strict_types=1);

namespace App\Model\Entity;

use Cake\ORM\Entity;

class Tag extends Entity
{
    protected array $_accessible = [
        'title' => true,
    ];

    // A linha da tabela de junção não entra no JSON, como na versão Go.
    protected array $_hidden = ['_joinData'];
}
