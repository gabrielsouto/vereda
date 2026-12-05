<?php
declare(strict_types=1);

// Engines de log do CakePHP 5.4.5 com o mesmo roteiro do Go, em JSON.
// Uso: php log-engines-fixture.php <pasta-vazia>
require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Console\ConsoleOutput;
use Cake\Log\Engine\ArrayLog;
use Cake\Log\Engine\ConsoleLog;
use Cake\Log\Engine\FileLog;

$dir = rtrim($argv[1], '/\\') . DIRECTORY_SEPARATOR;
$levels = ['debug', 'info', 'notice', 'warning', 'error', 'critical', 'alert', 'emergency'];
$report = [];

// Linha do DefaultFormatter, sem a data, e interpolação de {chave}.
$memory = new ArrayLog();
foreach ($levels as $level) {
    $memory->log($level, 'mensagem ' . $level);
}
$memory->log('info', 'usuário {user} entrou', ['user' => 'ana']);
$report['memory'] = $memory->read();
$memory->clear();
$report['memory_cleared'] = $memory->read();

// Data no formato Y-m-d H:i:s.
$dated = new FileLog(['path' => $dir, 'file' => 'datado', 'size' => 0]);
$dated->log('warning', 'com data');
$report['dated'] = trim((string)file_get_contents($dir . 'datado.log'));

// Rotação: 100 bytes por arquivo e dois girados.
$rotating = new FileLog(['path' => $dir, 'file' => 'girando', 'size' => 100, 'rotate' => 2]);
for ($i = 1; $i <= 12; $i++) {
    $rotating->log('info', sprintf('linha %02d com algum texto', $i));
    if ($i % 2 === 0) {
        usleep(1050000); // cada rotação num segundo, como o nome .<unix> exige
    }
}
$rotated = glob($dir . 'girando.log.*');
sort($rotated);
$report['rotation'] = [
    'rotated' => count($rotated),
    'current' => array_map(fn($l) => substr($l, 20), file($dir . 'girando.log', FILE_IGNORE_NEW_LINES)),
    'oldest' => array_map(fn($l) => substr($l, 20), file($rotated[0], FILE_IGNORE_NEW_LINES)),
];

// rotate 0 apaga o arquivo cheio.
$dropping = new FileLog(['path' => $dir, 'file' => 'descarte', 'size' => 50, 'rotate' => 0]);
for ($i = 1; $i <= 5; $i++) {
    $dropping->log('info', sprintf('linha %02d com algum texto', $i));
}
$report['drop'] = [
    'rotated' => count(glob($dir . 'descarte.log.*')),
    'current' => array_map(fn($l) => substr($l, 20), file($dir . 'descarte.log', FILE_IGNORE_NEW_LINES)),
];

// Console colorido e sem cor.
foreach (['color' => ConsoleOutput::COLOR, 'plain' => ConsoleOutput::PLAIN] as $name => $mode) {
    $path = $dir . "console-$name.txt";
    $console = new ConsoleLog(['stream' => $path, 'outputAs' => $mode]);
    foreach ($levels as $level) {
        $console->log($level, 'console ' . $level);
    }
    unset($console);
    gc_collect_cycles();
    $report['console_' . $name] = array_map(
        fn($l) => preg_replace('/\d{4}-\d\d-\d\d \d\d:\d\d:\d\d /', '', $l),
        file($path, FILE_IGNORE_NEW_LINES),
    );
}

echo json_encode($report, JSON_THROW_ON_ERROR | JSON_PRETTY_PRINT | JSON_UNESCAPED_UNICODE);
