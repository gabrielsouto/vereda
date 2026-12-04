<?php
declare(strict_types=1);

require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Database\Connection;
use Cake\Database\Driver\Sqlite;
use Cake\Log\Log;

$directory = rtrim($argv[1], '/\\') . DIRECTORY_SEPARATOR;
foreach (['debug', 'error', 'queries'] as $name) {
    $profile = Log::getConfig($name);
    Log::drop($name);
    $profile['path'] = $directory;
    // A CLI usa cli-debug e cli-error. Confira os destinos da aplicação HTTP.
    $profile['file'] = $name;
    unset($profile['url']);
    Log::setConfig($name, $profile);
}
Log::setConfig('all', ['className' => 'File', 'path' => $directory, 'file' => 'all', 'scopes' => []]);

foreach (['debug', 'info', 'notice', 'warning', 'error', 'critical', 'alert', 'emergency'] as $level) {
    Log::write($level, 'fixture:' . $level);
}
Log::info('fixture:audit', ['scope' => ['audit']]);
$database = new Connection(['driver' => Sqlite::class, 'database' => ':memory:', 'log' => true]);
$database->execute('SELECT 1 AS vereda_bootstrap_query')->fetch();

$result = [];
foreach (['debug', 'error', 'queries', 'all'] as $name) {
    $data = file_get_contents($directory . $name . '.log');
    preg_match_all('/fixture:([a-z]+)/', $data, $matches);
    $result[$name] = ['messages' => $matches[1], 'hasQuery' => str_contains($data, 'vereda_bootstrap_query')];
}
if (!$result['queries']['hasQuery']) {
    throw new RuntimeException('O log da consulta de referência não foi registrado.');
}
echo json_encode($result, JSON_THROW_ON_ERROR);
