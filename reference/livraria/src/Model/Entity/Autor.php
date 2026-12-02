<?php
declare(strict_types=1);

namespace App\Model\Entity;

use Cake\ORM\Entity;

final class Autor extends Entity
{
    protected array $_hidden = ['_joinData'];
}
