<?php
declare(strict_types=1);

// Envia uma mensagem pelo SmtpTransport do CakePHP 5.4.5 com AUTH e imprime
// "ok" ou "error". Uso:
//   php smtp-auth-fixture.php <host> <porta> <authType|-> <usuário> <segredo> <ca-file>
require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Mailer\Mailer;
use Cake\Mailer\TransportFactory;

[, $host, $port, $authType, $username, $secret, $cafile] = $argv;
$config = [
    'className' => 'Smtp',
    'host' => $host,
    'port' => (int)$port,
    'username' => $username,
    'password' => $secret,
    'client' => 'cake.localhost',
    'tls' => false,
    'timeout' => 5,
    // O Socket monta o contexto SSL mesmo em texto puro.
    'ssl_cafile' => $cafile,
];
if ($authType !== '-') {
    $config['authType'] = $authType;
}
TransportFactory::drop('auth');
TransportFactory::setConfig('auth', $config);
try {
    $mailer = new Mailer(['transport' => 'auth']);
    $mailer->setFrom('cms@example.org')->setTo('lia@example.org')->setSubject('AUTH')->deliver('corpo');
    echo "ok\n";
} catch (Throwable $e) {
    echo 'error ' . get_class($e) . ': ' . $e->getMessage() . "\n";
}
