<?php
declare(strict_types=1);

require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Cache\Cache;
use Cake\Core\Configure;

$directory = rtrim($argv[1], '/\\') . DIRECTORY_SEPARATOR;
$report = ['debug' => Configure::read('debug'), 'durations' => []];
foreach (['default', '_cake_model_', '_cake_translations_'] as $name) {
    $config = Cache::getConfig($name);
    Cache::drop($name);
    $config['path'] = $directory . $name . DIRECTORY_SEPARATOR;
    unset($config['url']);
    Cache::setConfig($name, $config);
    $duration = Cache::pool($name)->getConfig('duration');
    $now = time();
    $report['durations'][$name] = is_numeric($duration) ? (int)$duration : strtotime($duration, $now) - $now;
}

$file = ['className' => 'File', 'path' => $directory, 'duration' => 60];
$catalog = $file + ['prefix' => 'catalog_', 'groups' => ['articles']];
Cache::setConfig('catalog', $catalog);
Cache::setConfig('other', $file + ['prefix' => 'other_']);
Cache::setConfig('disabled', ['className' => 'Null']);
Cache::setConfig('memory', ['className' => 'Array']);
Cache::setConfig('fast', ['className' => 'Array', 'duration' => 1]);

$report['written'] = Cache::write('shared', 7, 'catalog') && Cache::write('shared', 9, 'other');
Cache::drop('catalog');
Cache::setConfig('catalog', $catalog);
$report['readAcrossInstances'] = Cache::read('shared', 'catalog');
Cache::clearGroup('articles', 'catalog');
$report['groupCleared'] = Cache::read('shared', 'catalog') === null;
$report['otherPrefix'] = Cache::read('shared', 'other');
$report['disabled'] = Cache::write('ignored', 7, 'disabled') && Cache::read('ignored', 'disabled') === null;
Cache::write('private', 7, 'memory');
Cache::drop('memory');
Cache::setConfig('memory', ['className' => 'Array']);
$report['memoryIsolated'] = Cache::read('private', 'memory') === null;
Cache::write('short', 7, 'fast');
$report['beforeExpiry'] = Cache::read('short', 'fast');
sleep(2);
$report['expired'] = Cache::read('short', 'fast') === null;

echo json_encode($report, JSON_THROW_ON_ERROR);
