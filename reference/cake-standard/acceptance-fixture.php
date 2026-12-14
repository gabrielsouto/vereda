<?php
declare(strict_types=1);
require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Chronos\Chronos;
use Cake\Core\Container;
use Cake\Core\BasePlugin;
use Cake\Core\Configure;
use Cake\Core\Plugin;
use Cake\Command\PluginAssetsCopyCommand;
use Cake\Command\PluginAssetsSymlinkCommand;
use Cake\Command\PluginAssetsRemoveCommand;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOutput;
use Cake\Event\Event;
use Cake\Event\EventManager;
use Cake\Utility\Hash;
use Cake\Validation\Validation;

$validation = [];
foreach (['é🙂', 'abc', '', 'é', 'a'] as $v) {
    $validation[] = [Validation::lengthBetween($v, 2, 2), Validation::minLengthBytes($v, 2) && Validation::maxLengthBytes($v, 2)];
}
foreach (['a0b1c2d3-4567-489a-8bcd-0123456789ab','a0b1c2d3-4567-989a-8bcd-0123456789ab'] as $v) {
    $validation[] = Validation::uuid($v);
}
foreach (['::1','999.1.2.3'] as $v) {
    $validation[] = Validation::ip($v);
}
foreach (['2024-02-29','2025-02-29'] as $v) {
    $validation[] = Validation::date($v, 'ymd');
}
foreach ([-1,0,5,6] as $v) {
    $validation[] = Validation::range($v, 0, 5);
}
foreach (['ÁGUA','água','agua'] as $v) {
    $validation[] = Validation::inList($v, ['ÁGUA'], true);
}
$zone = new DateTimeZone('America/New_York');
$date = new Chronos('2024-01-31 12:30:00', $zone);
$calendar = [$date->addMonths(1)->format(DATE_ATOM), $date->subMonths(2)->format(DATE_ATOM)];
$from = new Chronos('2024-03-09 12:00:00', $zone);
$to = new Chronos('2024-03-11 12:00:00', $zone);
$calendar[] = $from->diffInDays($to, false);
$calendar[] = $to->diffInDays($from, false);
$doc = ['rows' => [['id'=>1,'name'=>'a'],['id'=>2,'name'=>'b']], 'extra'=>['value'=>7]];
$hash = [Hash::extract($doc, 'rows.{n}.id'), Hash::flatten($doc), Hash::remove($doc, 'extra.value')];
// Remove comparison uses map keys, not PHP sparse numeric arrays.
$hash[2] = Hash::remove($doc, 'rows.0.name');

$manager = new EventManager();
$order = [];
$manager->on('fixture', ['priority'=>20], function (Event $e) use (&$order): void { $order[] = 20; });
$manager->on('fixture', ['priority'=>10], function (Event $e) use (&$order): void { $order[] = 10; $e->setResult('final'); $e->stopPropagation(); });
$manager->on('fixture', ['priority'=>1], function (Event $e) use (&$order): void { $order[] = 1; $e->setResult('initial'); });
$event = $manager->dispatch(new Event('fixture'));
$events = [$order, $event->getResult(), $event->isStopped()];
$container = new Container();
$calls = 0;
$container->addShared('shared', function () use (&$calls) { return ++$calls; });
$container->add('transient', function () use (&$calls) { return ++$calls; });
$services = [$container->get('shared'), $container->get('shared'), $container->get('transient'), $container->get('transient')];

$root = $argv[1];
foreach (['public', 'core/webroot', 'reports/webroot'] as $dir) {
    mkdir($root . '/' . $dir, 0755, true);
}
file_put_contents($root . '/core/webroot/core.css', 'core');
file_put_contents($root . '/reports/webroot/report.css', 'one');
$app = new App\Application(CONFIG);
$app->addPlugin(new BasePlugin(['name'=>'Core','path'=>$root.'/core/']));
$app->addPlugin(new BasePlugin(['name'=>'Reports','path'=>$root.'/reports/']));
Plugin::setCollection($app->getPlugins());
Configure::write('App.wwwRoot', $root . '/public/');
$io = new ConsoleIo(new ConsoleOutput('php://memory'), new ConsoleOutput('php://stderr'));
$run = function (string $class, array $args = []) use ($io): void {
    if ((new $class())->run($args, $io) !== 0) {
        throw new RuntimeException($class . ' failed');
    }
};
$target = $root . '/public/reports/report.css';
$run(PluginAssetsCopyCommand::class);
$assets = [file_get_contents($target)];
file_put_contents($root . '/reports/webroot/report.css', 'two');
$run(PluginAssetsCopyCommand::class, ['Reports']);
$assets[] = file_get_contents($target);
$run(PluginAssetsCopyCommand::class, ['Reports','--overwrite']);
$assets[] = file_get_contents($target);
$run(PluginAssetsRemoveCommand::class, ['Reports']);
$run(PluginAssetsSymlinkCommand::class, ['Reports','--relative']);
$assets[] = file_get_contents($target);
$link = readlink($root . '/public/reports');
$assets[] = is_string($link) && !str_starts_with($link, '/');
$run(PluginAssetsRemoveCommand::class, ['Reports']);
$assets[] = !file_exists($target);
$assets[] = file_get_contents($root . '/public/core/core.css');
$assets[] = file_get_contents($root . '/reports/webroot/report.css');
echo json_encode(compact('validation','calendar','hash','events','services','assets'), JSON_THROW_ON_ERROR);
