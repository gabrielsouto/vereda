<?php
declare(strict_types=1);

require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Mailer\Mailer;
use Cake\Mailer\TransportFactory;
use Cake\Network\Exception\SocketException;

// Socket inicializa o contexto SSL mesmo para o SMTP local em texto puro.
// A instalação limpa pode não trazer composer/ca-bundle.
$transport = TransportFactory::getConfig('default');
TransportFactory::drop('default');
$transport['ssl_cafile'] = $argv[1];
TransportFactory::setConfig('default', $transport);

Mailer::setConfig('editorial', [
    'transport' => 'default',
    'from' => ['equipe@example.test' => 'Equipe'],
    'to' => ['lia@example.test' => 'Lia'],
    'replyTo' => ['editor@example.test' => 'Editor'],
    'cc' => 'rui@example.test',
    'bcc' => 'arquivo@example.test',
    'subject' => 'Pauta editorial',
    'headers' => ['X-Fixture' => 'editorial'],
]);
$mailer = new Mailer('editorial');
$mailer->deliver('Olá, equipe.');

$refused = false;
try {
    $mailer = new Mailer('editorial');
    $mailer->setTo('recusado@example.test')->deliver('Olá, equipe.');
} catch (SocketException $exception) {
    $refused = str_contains($exception->getMessage(), '550');
}
echo json_encode(['refused' => $refused], JSON_THROW_ON_ERROR);
