<?php
declare(strict_types=1);

namespace App\Model\Entity;

use Cake\ORM\Entity;

class User extends Entity
{
    protected array $_accessible = [
        'email' => true,
    ];

    // O hash da senha nunca sai no JSON nem na sessão serializada para a view.
    protected array $_hidden = ['password'];
}
