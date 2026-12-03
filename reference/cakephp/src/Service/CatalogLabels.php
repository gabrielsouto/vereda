<?php
declare(strict_types=1);

namespace App\Service;

final class CatalogLabels
{
    private array $memo = [];

    public function label(string $title): string
    {
        return $this->memo[$title] ??= trim($title);
    }
}
