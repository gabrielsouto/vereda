<?php
declare(strict_types=1);

namespace App\Model\Entity;

use Cake\ORM\Entity;

class Article extends Entity
{
    // id e slug não podem vir do corpo da requisição.
    protected array $_accessible = [
        'title' => true,
        'user_id' => true,
    ];

    // O slug serve aos links HTML e fica fora do JSON, como o json:"-" da versão Go.
    protected array $_hidden = ['slug'];
}
