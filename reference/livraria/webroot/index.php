<?php
declare(strict_types=1);

use App\Application;
use Cake\Http\Server;

require dirname(__DIR__) . '/vendor/autoload.php';
define('CORE_PATH', dirname(__DIR__) . '/vendor/cakephp/cakephp/');

$server = new Server(new Application(dirname(__DIR__) . '/config'));
$server->emit($server->run());
