<?php
declare(strict_types=1);

namespace App\Model\Entity;

use Cake\ORM\Entity;

final class ItemPedido extends Entity
{
    protected array $_hidden = ['pedido_id'];
}
