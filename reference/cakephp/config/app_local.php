<?php
declare(strict_types=1);

use App\Log\Engine\CorrelatedFileLog;
use Cake\Cache\Engine\ArrayEngine;
use Cake\Cache\Engine\FileEngine;
use Cake\Database\Driver\Mysql;
use Cake\Database\Driver\Sqlserver;
use Cake\Mailer\Transport\DebugTransport;
use Cake\Mailer\Transport\SmtpTransport;

// Configuração exclusiva para os contêineres de desenvolvimento do Vereda.
// CMS_MYSQL_URL (scripts/mysql-local.ps1) escolhe o MySQL; sem ela, vale
// CMS_SQLSERVER_DSN (scripts/sqlserver-local.ps1).
$benchmark = getenv('VEREDA_BENCH_APP');
$mysql = getenv('CMS_MYSQL_URL');

if ($mysql) {
    $url = parse_url($mysql);
    $datasource = [
        'driver' => Mysql::class,
        'host' => $url['host'],
        'port' => $url['port'],
        'username' => $url['user'],
        'password' => $url['pass'],
        'database' => ltrim($url['path'], '/'),
        'encoding' => 'utf8mb4',
        'log' => !$benchmark,
    ];
} else {
    $dsn = parse_url((string)getenv('CMS_SQLSERVER_DSN'));
    parse_str($dsn['query'], $options);
    $datasource = [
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
    ];
}

// Cache do catálogo, como data.CatalogCache no Go: com CMS_CACHE_DIR usa
// arquivos compartilhados entre o servidor e o console; sem ela, memória.
// CMS_CACHE_DURATION aceita segundos no formato do Go, como 90s.
$cacheDir = getenv('CMS_CACHE_DIR');
$cacheSeconds = preg_match('/\A([1-9][0-9]*)s\z/', (string)getenv('CMS_CACHE_DURATION'), $match) ? (int)$match[1] : 3600;

// Com CMS_LOG_DIR, os destinos espelham os do Go: debug e error sem escopo,
// queries, request e audit por escopo, todos com request_id e credenciais
// mascaradas.
$logDir = getenv('CMS_LOG_DIR');
$log = [];
if ($logDir) {
    $file = static fn(string $name, array $options): array => $options + [
        'className' => CorrelatedFileLog::class,
        'path' => rtrim($logDir, '/' . DS) . DS,
        'file' => $name,
        'url' => null,
    ];
    $log = ['Log' => [
        'debug' => $file('debug', ['levels' => ['notice', 'info', 'debug'], 'scopes' => null]),
        'error' => $file('error', ['levels' => ['warning', 'error', 'critical', 'alert', 'emergency'], 'scopes' => null]),
        'queries' => $file('queries', ['scopes' => ['cake.database.queries']]),
        'request' => $file('request', ['scopes' => ['request']]),
        'audit' => $file('audit', ['scopes' => ['audit']]),
    ]];
}

// Com CMS_SMTP_ADDR (host:porta), o e-mail sai por SMTP, como mail.Profile no
// Go; sem ela, o DebugTransport só monta a mensagem.
$smtp = getenv('CMS_SMTP_ADDR');
$transport = ['className' => DebugTransport::class];
if ($smtp) {
    [$smtpHost, $smtpPort] = explode(':', $smtp, 2);
    $transport = [
        'className' => SmtpTransport::class,
        'host' => $smtpHost,
        'port' => (int)$smtpPort,
        'timeout' => 10,
        'client' => 'cms.localhost',
        'tls' => false,
        'username' => null,
        'password' => null,
    ];
}

return $log + [
    'EmailTransport' => ['default' => $transport],
    'debug' => false,
    'Security' => ['salt' => getenv('SECURITY_SALT')],
    'Datasources' => ['default' => $datasource],
    // O cache de esquema usa o nome da conexão; um prefixo por banco evita que o
    // servidor do MySQL leia o esquema guardado pelo do SQL Server, e vice-versa.
    'Cache' => [
        '_cake_model_' => ['prefix' => ($mysql ? 'mysql' : 'sqlserver') . '_cake_model_'],
        'catalog' => [
            'className' => $cacheDir ? FileEngine::class : ArrayEngine::class,
            'path' => $cacheDir ? rtrim($cacheDir, '/' . DS) . DS : CACHE,
            'prefix' => 'cms_',
            'duration' => '+' . $cacheSeconds . ' seconds',
            'groups' => ['articles'],
        ],
    ],
];
