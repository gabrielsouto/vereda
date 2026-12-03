<?php
declare(strict_types=1);

namespace App\Test\Fixture;

use Cake\TestSuite\Fixture\TestFixture;

final class SuiteArticlesFixture extends TestFixture
{
    public string $table = 'articles';

    public array $records = [
        ['id' => 55, 'title' => 'Pauta isolada da suíte', 'slug' => 'pauta-da-suite', 'user_id' => 7],
    ];
}
