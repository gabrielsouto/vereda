<?php
declare(strict_types=1);

require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Database\Connection;
use Cake\Database\Driver\Sqlite;
use Cake\Datasource\ConnectionManager;

ConnectionManager::drop('default');
$result = [];
foreach (['default' => 7, 'audit' => 9] as $name => $seed) {
    ConnectionManager::setConfig($name, ['className' => Connection::class, 'driver' => Sqlite::class, 'database' => ':memory:']);
    $connection = ConnectionManager::get($name);
    $connection->execute('CREATE TABLE fixture (id INTEGER NOT NULL)');
    $connection->execute('INSERT INTO fixture (id) VALUES (?)', [$seed], ['integer']);
}
foreach (['default', 'audit'] as $name) {
    $statement = ConnectionManager::get($name)->execute('SELECT id FROM fixture');
    $result[$name] = array_map(static fn ($row) => (int)$row['id'], $statement->fetchAll('assoc'));
}
$result['differentPools'] = ConnectionManager::get('default') !== ConnectionManager::get('audit');
$result['samePool'] = ConnectionManager::get('default') === ConnectionManager::get('default');
echo json_encode($result, JSON_THROW_ON_ERROR);
