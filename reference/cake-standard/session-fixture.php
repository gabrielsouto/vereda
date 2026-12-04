<?php
declare(strict_types=1);

require 'vendor/autoload.php';
require 'config/bootstrap.php';

function connectionForSession(string $database): Cake\Database\Connection
{
    return new Cake\Database\Connection(['driver' => Cake\Database\Driver\Sqlite::class, 'database' => $database]);
}

function newSession(Cake\Database\Connection $conn): Cake\Http\Session\DatabaseSession
{
    $locator = new Cake\ORM\Locator\TableLocator();
    $locator->setConfig('Sessions', ['connection' => $conn, 'table' => 'sessions', 'allowFallbackClass' => true]);
    return (new Cake\Http\Session\DatabaseSession(['tableLocator' => $locator]))->setTimeout(60);
}

$conn = connectionForSession($argv[1]);
$conn->execute(file_get_contents($argv[2]));
$first = newSession($conn);
$second = newSession(connectionForSession($argv[1]));
$report = [];
$report['inserted'] = $first->write('alpha', '7');
$report['read'] = (int)$second->read('alpha');
$report['updated'] = $second->write('alpha', '9');
$report['read_after_update'] = (int)$first->read('alpha');
$report['deleted'] = $first->destroy('alpha');
$report['missing'] = $second->read('alpha') === '';
$report['created_expired'] = $first->setTimeout(-120)->write('expired', '7');
$report['purged'] = $second->gc(0);
$report['expired_missing'] = $first->read('expired') === '';
echo json_encode($report, JSON_THROW_ON_ERROR);
