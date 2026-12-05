<?php
declare(strict_types=1);

// Executa o mesmo roteiro em cada engine de cache do CakePHP 5.4.5 e imprime
// o resultado de cada passo em JSON. Uso (no contêiner com as extensões):
//   php cache-engines-fixture.php <redis-host> <redis-porta> <memcached-host> <memcached-porta> <pasta>
require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Cache\Cache;

[$redisHost, $redisPort, $memcachedHost, $memcachedPort, $dir] = array_slice($argv, 1);
$prefix = 'paridade_' . bin2hex(random_bytes(4)) . '_';
$engines = [
    'memory' => ['className' => 'Array'],
    'apcu' => ['className' => 'Apcu'],
    'file' => ['className' => 'File', 'path' => rtrim($dir, '/') . '/'],
    'redis' => ['className' => 'Redis', 'server' => $redisHost, 'port' => (int)$redisPort],
    'memcached' => ['className' => 'Memcached', 'servers' => [$memcachedHost . ':' . $memcachedPort]],
    'null' => ['className' => 'Null'],
];

function attempt(callable $step): mixed
{
    try {
        $value = $step();
    } catch (Throwable $e) {
        return 'error';
    }
    if ($value === false) {
        return false;
    }

    return $value;
}

$report = [];
foreach ($engines as $name => $config) {
    foreach (['main' => [], 'grouped' => ['groups' => ['g']], 'short' => ['duration' => 1]] as $suffix => $extra) {
        Cache::drop("{$name}_{$suffix}");
        Cache::setConfig("{$name}_{$suffix}", $extra + $config + ['prefix' => $prefix . $suffix . '_', 'duration' => 3600]);
    }
    $c = "{$name}_main";
    $r = [];
    $r['write'] = attempt(fn() => Cache::write('a', 'x', $c));
    $r['read'] = Cache::read('a', $c);
    $r['add_existing'] = attempt(fn() => Cache::add('a', 'y', $c));
    $r['add_new'] = attempt(fn() => Cache::add('b', 'z', $c));
    $r['read_after_add'] = Cache::read('a', $c);
    $many = Cache::readMany(['a', 'b', 'c'], $c);
    $r['read_many'] = array_keys(array_filter($many, fn($v) => $v !== null));
    $r['increment_new'] = attempt(fn() => Cache::increment('n', 1, $c));
    $r['increment_5'] = attempt(fn() => Cache::increment('n', 5, $c));
    $r['decrement_2'] = attempt(fn() => Cache::decrement('n', 2, $c));
    $r['read_counter'] = attempt(fn() => Cache::read('n', $c));
    Cache::write('m', 3, $c);
    $r['decrement_below_zero'] = attempt(fn() => Cache::decrement('m', 5, $c));
    $r['delete_many'] = attempt(fn() => Cache::deleteMany(['a', 'b'], $c));
    $r['read_deleted'] = Cache::read('a', $c);
    $r['read_missing'] = Cache::read('nunca', $c);
    $g = "{$name}_grouped";
    Cache::write('k', 'v', $g);
    $r['group_before'] = Cache::read('k', $g);
    Cache::clearGroup('g', $g);
    $r['group_after'] = Cache::read('k', $g);
    Cache::write('c', 'v', $c);
    $r['clear'] = attempt(fn() => Cache::clear($c));
    $r['read_cleared'] = Cache::read('c', $c);
    $s = "{$name}_short";
    Cache::write('e', 'v', $s);
    $r['expire_before'] = Cache::read('e', $s);
    $report[$name] = $r;
}
sleep(3);
foreach (array_keys($engines) as $name) {
    $report[$name]['expire_after'] = Cache::read('e', "{$name}_short");
    Cache::clear("{$name}_main");
    Cache::clear("{$name}_short");
    Cache::clear("{$name}_grouped");
}
echo json_encode($report, JSON_THROW_ON_ERROR | JSON_PRETTY_PRINT);
