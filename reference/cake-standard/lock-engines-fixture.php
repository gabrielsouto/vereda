<?php
declare(strict_types=1);

// Locks do CakePHP 5.4.5 para os comparadores do Vereda. Roda no contêiner
// vereda-cake-engines:8.5 (phpredis e memcached). Modos:
//   scenario <redis-host> <redis-porta> <memcached-host> <memcached-porta> <pasta>
//       mesmo roteiro em cada engine com dois titulares, em JSON;
//   hold <engine> <recurso> <segundos> <host> <porta>
//       adquire, imprime "acquired <token>", segura e libera ("released 1|0");
//   check <engine> <recurso> <host> <porta>
//       imprime {"locked":…,"acquired":…} sem manter o lock.
require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Lock\AcquiredLock;
use Cake\Lock\Engine\FileLockEngine;
use Cake\Lock\Engine\MemcachedLockEngine;
use Cake\Lock\Engine\NullLockEngine;
use Cake\Lock\Engine\RedisLockEngine;
use Cake\Lock\LockEngine;

function engine(string $name, string $host = '', int $port = 0, string $dir = ''): LockEngine
{
    $engine = match ($name) {
        'file' => new FileLockEngine(),
        'redis' => new RedisLockEngine(),
        'memcached' => new MemcachedLockEngine(),
        'null' => new NullLockEngine(),
    };
    $config = match ($name) {
        'file' => ['path' => $dir],
        'redis' => ['host' => $host, 'port' => $port, 'persistent' => false],
        'memcached' => ['servers' => [[$host, $port]]],
        'null' => [],
    };
    $engine->init($config);

    return $engine;
}

$mode = $argv[1];
if ($mode === 'hold') {
    [, , $name, $resource, $seconds, $host, $port] = $argv;
    $engine = engine($name, $host, (int)$port);
    $lock = $engine->acquireBlocking($resource, 60, 30);
    echo 'acquired ' . $lock->getToken() . "\n";
    flush();
    sleep((int)$seconds);
    echo 'released ' . (int)$engine->release($lock) . "\n";
    exit(0);
}
if ($mode === 'check') {
    [, , $name, $resource, $host, $port] = $argv;
    $engine = engine($name, $host, (int)$port);
    $locked = $engine->isLocked($resource);
    $lock = $engine->acquire($resource, 5);
    if ($lock !== null) {
        $engine->release($lock);
    }
    echo json_encode(['locked' => $locked, 'acquired' => $lock !== null]) . "\n";
    exit(0);
}

[, , $redisHost, $redisPort, $memcachedHost, $memcachedPort, $dir] = $argv;
$hosts = ['redis' => [$redisHost, (int)$redisPort], 'memcached' => [$memcachedHost, (int)$memcachedPort]];
$resource = 'paridade ' . bin2hex(random_bytes(4));
$report = [];
$held = [];
foreach (['file', 'redis', 'memcached', 'null'] as $name) {
    [$host, $port] = $hosts[$name] ?? ['', 0];
    // Dois engines distintos fazem o papel de dois processos.
    $a = engine($name, $host, $port, $dir);
    $b = engine($name, $host, $port, $dir);
    $r = [];
    $lock = $a->acquire($resource, 30);
    $r['acquire'] = $lock !== null;
    $r['acquire_other'] = $b->acquire($resource, 30) !== null;
    $r['is_locked'] = $b->isLocked($resource);
    $r['release_foreign'] = $b->release(new AcquiredLock($resource, str_repeat('0', 32), 30, microtime(true), $b));
    $r['refresh'] = $a->refresh($lock, 30);
    $r['release'] = $a->release($lock);
    $r['is_locked_after'] = $b->isLocked($resource);
    $r['release_again'] = $a->release($lock);

    $lock = $a->acquire($resource, 30);
    $r['wait_short'] = $b->acquireBlocking($resource, 30, 1) !== null;
    $a->release($lock);
    $other = $b->acquireBlocking($resource, 30, 1);
    $r['wait_after_release'] = $other !== null;
    if ($other !== null) {
        $b->release($other);
    }

    $lock = $a->acquire($resource, 30);
    $r['force_release'] = $b->forceRelease($resource);
    $r['is_locked_forced'] = $b->isLocked($resource);
    $r['acquire_after_force'] = ($c = $b->acquire($resource, 30)) !== null;
    $r['refresh_after_force'] = $a->refresh($lock, 30);
    $r['release_after_force'] = $a->release($lock);
    if ($c !== null) {
        $b->release($c);
    }
    $b->forceRelease($resource);

    $held[$name] = [$a, $b, $a->acquire($resource, 1)];
    $report[$name] = $r;
}
sleep(3);
foreach ($held as $name => [$a, $b, $lock]) {
    $report[$name]['is_locked_expired'] = $b->isLocked($resource);
    $taken = $b->acquire($resource, 30);
    $report[$name]['acquire_expired'] = $taken !== null;
    $report[$name]['refresh_lost'] = $a->refresh($lock, 30);
    $report[$name]['release_lost'] = $a->release($lock);
    $report[$name]['is_locked_taken'] = $b->isLocked($resource);
    $report[$name]['release_taken'] = $taken !== null && $b->release($taken);
    $b->forceRelease($resource);
}
echo json_encode($report, JSON_THROW_ON_ERROR | JSON_PRETTY_PRINT);
