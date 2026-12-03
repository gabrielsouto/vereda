<?php
declare(strict_types=1);

use Migrations\BaseMigration;

/**
 * Versão 4 do CMS Go: índice de preço e coluna de resumo. O rollback desfaz
 * as duas mudanças.
 */
class IndexPriceAndAddSummary extends BaseMigration
{
    public function change(): void
    {
        $this->table('volumes')
            ->addIndex(['price'], ['name' => 'volumes_price_idx'])
            ->addColumn('summary', 'text', ['null' => true])
            ->update();
    }
}
