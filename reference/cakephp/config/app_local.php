<?php
declare(strict_types=1);

use Cake\Database\Driver\Sqlserver;

// Configuração exclusiva para o contêiner de desenvolvimento do Vereda.
$dsn = parse_url((string)getenv('CMS_SQLSERVER_DSN'));
parse_str($dsn['query'], $options);
$benchmark = getenv('VEREDA_BENCH_APP');

return [
    'debug' => false,
    'Security' => ['salt' => getenv('SECURITY_SALT')],
    'Datasources' => ['default' => [
        'driver' => Sqlserver::class,
        'host' => $dsn['host'],
        'port' => $dsn['port'],
        'username' => $dsn['user'],
        'password' => $dsn['pass'],
        'database' => $options['database'],
        'encoding' => PDO::SQLSRV_ENCODING_UTF8,
        'encrypt' => true,
        'trustServerCertificate' => true,
        'app' => $benchmark ?: null,
        'connectionPooling' => $benchmark ? '1' : null,
        'log' => !$benchmark,
    ]],
];
