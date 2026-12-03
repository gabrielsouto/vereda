<?php
declare(strict_types=1);

namespace App\Test\TestCase\Integration;

use Cake\Datasource\ConnectionManager;
use Cake\TestSuite\Fixture\FixtureStrategyInterface;
use Cake\TestSuite\Fixture\TransactionStrategy;
use Cake\TestSuite\IntegrationTestTrait;
use Cake\TestSuite\TestCase;

final class TransactionalCatalogTest extends TestCase
{
    use IntegrationTestTrait;

    protected array $fixtures = ['app.SuiteArticles'];

    protected function getFixtureStrategy(): FixtureStrategyInterface
    {
        return new TransactionStrategy();
    }

    public function testEditsFixture(): void
    {
        $this->exerciseFixture('Mudança local do primeiro teste');
    }

    public function testStartsFromSameFixture(): void
    {
        $this->exerciseFixture('Mudança local do segundo teste');
    }

    protected function tearDown(): void
    {
        parent::tearDown();
        $row = ConnectionManager::get('test')->execute('SELECT id FROM articles WHERE id = 55')->fetch('assoc');
        $this->assertFalse($row);
    }

    private function exerciseFixture(string $change): void
    {
        $this->configRequest(['headers' => ['Accept' => 'application/json']]);
        $this->get('/api/access/articles/55');
        $this->assertResponseCode(401);

        $this->session(['Auth' => ['id' => 7, 'email' => 'lia@example.org']]);
        $this->assertFixtureTitle('Pauta isolada da suíte');
        ConnectionManager::get('test')->execute('UPDATE articles SET title = ? WHERE id = 55', [$change]);
        $this->assertFixtureTitle($change);
    }

    private function assertFixtureTitle(string $title): void
    {
        $this->get('/api/access/articles/55');
        $this->assertResponseOk();
        $this->assertSession('lia@example.org', 'Auth.email');
        $this->assertContentType('application/json');
        $this->assertSame([
            'method' => 'session',
            'article' => ['id' => 55, 'title' => $title, 'user_id' => 7],
        ], json_decode((string)$this->_response->getBody(), true, 512, JSON_THROW_ON_ERROR));
    }
}
