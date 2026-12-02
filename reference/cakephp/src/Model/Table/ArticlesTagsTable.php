<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

/**
 * Tabela de junção de Articles belongsToMany Tags. O esqueleto desliga as
 * classes de Table genéricas (allowFallbackClass(false)), então ela precisa existir.
 */
class ArticlesTagsTable extends Table
{
}
