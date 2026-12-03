<?php
declare(strict_types=1);

use Cake\Core\Configure;
use Cake\Database\Connection;
use Cake\Database\Driver\Sqlite;
use Cake\Datasource\ConnectionManager;
use Cake\TestSuite\Fixture\SchemaLoader;

require dirname(__DIR__) . '/vendor/autoload.php';

// O bootstrap normal exige configuração de desenvolvimento. A suíte substitui
// a conexão padrão antes de qualquer consulta, mantendo os dados em SQLite.
putenv('CMS_MYSQL_URL=mysql://fixture:fixture@127.0.0.1:1/unused');
putenv('SECURITY_SALT=fixture-da-suite-vereda');
require dirname(__DIR__) . '/config/bootstrap.php';

Configure::write('App.fullBaseUrl', 'http://localhost');
Configure::write('Cache.disable', true);
ConnectionManager::drop('test');
ConnectionManager::setConfig('test', [
    'className' => Connection::class,
    'driver' => Sqlite::class,
    'database' => ':memory:',
    'cacheMetadata' => false,
]);
ConnectionManager::alias('test', 'default');
ConnectionManager::get('test')->execute('PRAGMA foreign_keys = ON');

$fixtures = getenv('VEREDA_CMS_FIXTURES');
if (!$fixtures || !is_file($fixtures . '/schema.sql')) {
    throw new RuntimeException('Defina VEREDA_CMS_FIXTURES com o caminho de examples/cms/data.');
}
$files = [$fixtures . '/schema.sql', $fixtures . '/seed.sql', ...glob($fixtures . '/sqlite/*.sql')];
(new SchemaLoader())->loadSqlFiles($files, 'test', false);

// O identificador precisa estar definido antes da saída do PHPUnit.
session_id('vereda-suite');
