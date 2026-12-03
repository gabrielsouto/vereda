<?php
declare(strict_types=1);

namespace App\Lock\Engine;

use Cake\Database\Connection;
use Cake\Database\Driver\Mysql;
use Cake\Database\Exception\QueryException;
use Cake\Datasource\ConnectionManager;
use Cake\Lock\AcquiredLock;
use Cake\Lock\LockEngine;

/**
 * Locks na tabela vereda_locks, a mesma usada por lock.SQL no Go. O núcleo
 * traz File, Redis e Memcached; esta engine leva ao banco da aplicação o
 * mesmo contrato: token por aquisição, prazo em milissegundos e liberação ou
 * renovação só pelo titular dentro do prazo.
 */
final class DatabaseLockEngine extends LockEngine
{
    /**
     * @var array<string, mixed>
     */
    protected array $_defaultConfig = [
        'prefix' => 'lock_',
        'ttl' => 300,
        'connection' => 'default',
        'table' => 'vereda_locks',
    ];

    private function db(): Connection
    {
        /** @var \Cake\Database\Connection */
        return ConnectionManager::get($this->getConfig('connection'));
    }

    private function now(): int
    {
        return (int)floor(microtime(true) * 1000);
    }

    private function table(): string
    {
        return (string)$this->getConfig('table');
    }

    public function acquire(string $resource, int $ttl = 300): ?AcquiredLock
    {
        $key = $this->key($resource);
        $token = $this->generateToken();
        $now = $this->now();
        $db = $this->db();
        $db->execute("DELETE FROM {$this->table()} WHERE name = ? AND expires_at <= ?", [$key, $now]);
        $dual = $db->getDriver() instanceof Mysql ? ' FROM DUAL' : '';
        try {
            $inserted = $db->execute(
                "INSERT INTO {$this->table()} (name, token, expires_at) SELECT ?, ?, ?{$dual} " .
                "WHERE NOT EXISTS (SELECT 1 FROM {$this->table()} WHERE name = ?)",
                [$key, $token, $now + $ttl * 1000, $key],
            )->rowCount();
        } catch (QueryException) {
            // Outro processo inseriu a mesma chave primária na mesma disputa.
            $inserted = 0;
        }

        return $inserted === 1 ? new AcquiredLock($resource, $token, $ttl, microtime(true), $this) : null;
    }

    public function release(AcquiredLock $lock): bool
    {
        return $this->db()->execute(
            "DELETE FROM {$this->table()} WHERE name = ? AND token = ? AND expires_at > ?",
            [$this->key($lock->getResource()), $lock->getToken(), $this->now()],
        )->rowCount() === 1;
    }

    public function refresh(AcquiredLock $lock, ?int $ttl = null): bool
    {
        $now = $this->now();

        return $this->db()->execute(
            "UPDATE {$this->table()} SET expires_at = ? WHERE name = ? AND token = ? AND expires_at > ?",
            [$now + ($ttl ?? $lock->getTtl()) * 1000, $this->key($lock->getResource()), $lock->getToken(), $now],
        )->rowCount() === 1;
    }

    public function isLocked(string $resource): bool
    {
        return (int)$this->db()->execute(
            "SELECT COUNT(*) FROM {$this->table()} WHERE name = ? AND expires_at > ?",
            [$this->key($resource), $this->now()],
        )->fetchColumn(0) > 0;
    }

    public function forceRelease(string $resource): bool
    {
        $this->db()->execute("DELETE FROM {$this->table()} WHERE name = ?", [$this->key($resource)]);

        return true;
    }
}
