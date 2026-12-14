<?php
declare(strict_types=1);

use Cake\Database\Connection;
use Cake\Database\Driver\Sqlite;
use Cake\ORM\TableRegistry;

require 'vendor/autoload.php';
require 'config/bootstrap.php';

$db = new Connection(['driver' => Sqlite::class, 'database' => ':memory:']);
foreach (json_decode(stream_get_contents(STDIN), true, 512, JSON_THROW_ON_ERROR) as $sql) {
    $db->execute($sql);
}
$locator = TableRegistry::getTableLocator();
$locator->get('Teams', ['connection' => $db]);
$tickets = $locator->get('Tickets', ['connection' => $db]);
$tickets->belongsTo('Teams', ['foreignKey' => 'team_code', 'bindingKey' => 'code']);
$tickets->addBehavior('CounterCache', ['Teams' => [
    'total',
    'opened' => ['conditions' => ['state' => 'open']],
]]);
foreach ([2, null, null] as $page) {
    $tickets->getBehavior('CounterCache')->updateCounterCache('Teams', 1, $page);
    $result[] = $db->execute('SELECT total, opened FROM teams ORDER BY code')->fetchAll('num');
}
echo json_encode($result, JSON_THROW_ON_ERROR);
