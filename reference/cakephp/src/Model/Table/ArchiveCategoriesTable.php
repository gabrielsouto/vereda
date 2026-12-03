<?php
declare(strict_types=1);

namespace App\Model\Table;

final class ArchiveCategoriesTable extends CategoriesTable
{
    protected const SCOPE = 'archive';
    protected const LOCK = 'categories:archive';
}
