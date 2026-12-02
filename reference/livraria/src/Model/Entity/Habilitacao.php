<?php
declare(strict_types=1);

namespace App\Model\Entity;

use Cake\ORM\Entity;

final class Habilitacao extends Entity
{
    protected function _getCategoria(string $categoria): string
    {
        return rtrim($categoria, ' ');
    }
}
