<?php
declare(strict_types=1);

use Cake\Database\Driver\Mysql;
use Cake\Database\Driver\Sqlserver;
use Cake\Database\Connection;
use Cake\Datasource\ConnectionManager;
use Cake\Cache\Cache;
use Cake\Cache\Engine\FileEngine;

$mysql = getenv('LIVRARIA_MYSQL_URL');
$url = parse_url($mysql ?: (string)getenv('LIVRARIA_SQLSERVER_DSN'));
if (!isset($url['host'], $url['port'], $url['user'], $url['pass'])) {
    throw new RuntimeException('Configure a conexão com o banco da livraria');
}
parse_str($url['query'] ?? '', $options);
$config = [
    'className' => Connection::class,
    'cacheMetadata' => true,
    'driver' => $mysql ? Mysql::class : Sqlserver::class,
    'host' => $url['host'],
    'port' => $url['port'],
    'username' => rawurldecode($url['user']),
    'password' => rawurldecode($url['pass']),
    'database' => $mysql ? ltrim($url['path'], '/') : $options['database'],
];
if (!$mysql) {
    $config += [
        'encoding' => PDO::SQLSRV_ENCODING_UTF8,
        'encrypt' => 'yes',
        'trustServerCertificate' => 'yes',
        'app' => $options['app_name'] ?? null,
    ];
}
ConnectionManager::setConfig('default', $config);
Cache::setConfig('_cake_model_', [
    'className' => FileEngine::class,
    'path' => sys_get_temp_dir(),
    'prefix' => 'vereda_livraria_' . hash('sha256', $config['driver'] . $config['database']) . '_',
]);
