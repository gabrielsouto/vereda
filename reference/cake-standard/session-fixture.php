<?php
declare(strict_types=1);

require 'vendor/autoload.php';
require 'config/bootstrap.php';

final class FixtureFileSession extends Cake\Http\Session
{
    public function __construct(array $config = [])
    {
        parent::__construct($config);
        // Exercita o handler nativo mesmo quando a fixture roda pela CLI.
        $this->_isCLI = false;
    }
}

final class FixtureCustomStore implements SessionHandlerInterface
{
    private static array $records = [];

    public function __construct(private array $options)
    {
    }

    public function open(string $path, string $name): bool
    {
        return $this->options['prefix'] === 'fixture:';
    }

    public function close(): bool
    {
        return true;
    }

    public function read(string $id): string|false
    {
        $record = self::$records[$this->options['prefix'] . $id] ?? null;
        return $record !== null && $record['expires'] > time() ? $record['payload'] : '';
    }

    public function write(string $id, string $data): bool
    {
        self::$records[$this->options['prefix'] . $id] = ['payload' => $data, 'expires' => time() + 60];
        return true;
    }

    public function destroy(string $id): bool
    {
        unset(self::$records[$this->options['prefix'] . $id]);
        return true;
    }

    public function gc(int $max_lifetime): int|false
    {
        $count = 0;
        foreach (self::$records as $key => $record) {
            if (str_starts_with($key, $this->options['prefix']) && $record['expires'] <= time()) {
                unset(self::$records[$key]);
                $count++;
            }
        }
        return $count;
    }
}

function compareFileSession(string $directory, bool $custom = false): array
{
    $config = ['defaults' => 'cake', 'timeout' => 1, 'ini' => [
        'session.save_path' => $directory,
        'session.use_cookies' => 0,
        'session.gc_probability' => 0,
        'session.cookie_path' => '/cms',
        'session.cookie_domain' => 'example.test',
        'session.cookie_secure' => 1,
        'session.cookie_httponly' => 1,
        'session.cookie_samesite' => 'Strict',
        'session.cookie_lifetime' => 120,
    ]];
    if (ini_get('session.cookie_partitioned') !== false) {
        $config['ini']['session.cookie_partitioned'] = 1;
    }
    if ($custom) {
        $config['handler'] = ['engine' => '\\' . FixtureCustomStore::class, 'prefix' => 'fixture:'];
    }
    $open = static function (?string $id = null) use ($config): FixtureFileSession {
        $session = FixtureFileSession::create($config);
        $session->id($id ?? '');
        $session->start();
        return $session;
    };
    $first = $open();
    $first->write('user_id', 7);
    $id = $first->id();
    $report = ['inserted' => $first->close()];
    $second = $open($id);
    $report['read'] = $second->read('user_id');
    $second->write('user_id', 9);
    $report['updated'] = $second->close();
    $first = $open($id);
    $report['read_after_update'] = $first->read('user_id');
    $report['cookie'] = session_get_cookie_params();
    $first->renew();
    $newId = $first->id();
    $report['renewed'] = $newId !== $id;
    $first->close();
    $second = $open($id);
    $report['old_after_renew'] = $second->read('user_id') === null;
    $second->close();
    $first = $open($newId);
    $report['read_after_renew'] = $first->read('user_id');
    $first->destroy();
    $report['deleted'] = true;
    $second = $open($newId);
    $report['missing'] = $second->read('user_id') === null;
    $second->write('user_id', 7);
    $second->write('Config.time', time() - 120);
    $expired = $second->id();
    $report['created_expired'] = $second->close();
    $first = $open($expired);
    $report['expired_missing'] = $first->read('user_id') === null;
    $first->close();

    if ($custom) {
        $report['custom_selected'] = $first->engine() instanceof FixtureCustomStore;
        return $report;
    }

    $stale = $open();
    $stale->write('user_id', 7);
    $staleId = $stale->id();
    $stale->close();
    $active = $open();
    $active->write('user_id', 9);
    $activeId = $active->id();
    $active->close();
    $file = $directory . DIRECTORY_SEPARATOR . 'sess_' . $staleId;
    if (!is_file($file) || !touch($file, time() - 120)) {
        throw new RuntimeException('Não foi possível envelhecer o arquivo de sessão.');
    }
    $collector = $open();
    $deleted = session_gc();
    $collector->close();
    if ($deleted === false) {
        throw new RuntimeException('O handler de sessão do PHP não coletou os arquivos.');
    }
    clearstatcache(true, $file);
    $report['file_purged'] = !is_file($file);
    $active = $open($activeId);
    $report['file_active_after_purge'] = $active->read('user_id');
    $active->close();

    return $report;
}

function compareCacheSession(string $directory): array
{
    $config = ['className' => 'File', 'path' => $directory, 'prefix' => 'fixture_'];
    Cake\Cache\Cache::setConfig('session_fixture', $config + ['duration' => 60]);
    Cake\Cache\Cache::setConfig('session_expired', $config + ['duration' => -120]);
    $first = new Cake\Http\Session\CacheSession(['config' => 'session_fixture']);
    $second = new Cake\Http\Session\CacheSession(['config' => 'session_fixture']);
    $expired = new Cake\Http\Session\CacheSession(['config' => 'session_expired']);
    return [
        'inserted' => $first->write('alpha', '7'),
        'read' => (int)$second->read('alpha'),
        'updated' => $second->write('alpha', '9'),
        'read_after_update' => (int)$first->read('alpha'),
        'deleted' => $first->destroy('alpha'),
        'missing' => $second->read('alpha') === '',
        'created_expired' => $expired->write('expired', '7'),
        'expired_missing' => $first->read('expired') === '',
    ];
}

$mode = $argv[3] ?? 'database';
if (in_array($mode, ['file', 'cache', 'custom'], true)) {
    $report = $mode === 'cache' ? compareCacheSession($argv[1]) : compareFileSession($argv[1], $mode === 'custom');
    echo json_encode($report, JSON_THROW_ON_ERROR);
    exit;
}

function connectionForSession(string $database): Cake\Database\Connection
{
    return new Cake\Database\Connection(['driver' => Cake\Database\Driver\Sqlite::class, 'database' => $database]);
}

function newSession(Cake\Database\Connection $conn): Cake\Http\Session\DatabaseSession
{
    $locator = new Cake\ORM\Locator\TableLocator();
    $locator->setConfig('Sessions', ['connection' => $conn, 'table' => 'sessions', 'allowFallbackClass' => true]);
    return (new Cake\Http\Session\DatabaseSession(['tableLocator' => $locator]))->setTimeout(60);
}

$conn = connectionForSession($argv[1]);
$conn->execute(file_get_contents($argv[2]));
$first = newSession($conn);
$second = newSession(connectionForSession($argv[1]));
$report = [];
$report['inserted'] = $first->write('alpha', '7');
$report['read'] = (int)$second->read('alpha');
$report['updated'] = $second->write('alpha', '9');
$report['read_after_update'] = (int)$first->read('alpha');
$report['deleted'] = $first->destroy('alpha');
$report['missing'] = $second->read('alpha') === '';
$report['created_expired'] = $first->setTimeout(-120)->write('expired', '7');
$report['purged'] = $second->gc(0);
$report['expired_missing'] = $first->read('expired') === '';
echo json_encode($report, JSON_THROW_ON_ERROR);
