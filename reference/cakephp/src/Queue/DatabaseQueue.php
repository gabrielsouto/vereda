<?php
declare(strict_types=1);

namespace App\Queue;

use Cake\Database\Connection;
use Cake\Database\Driver\Sqlserver;
use Cake\Database\Exception\QueryException;
use Cake\Datasource\ConnectionManager;

/**
 * Fila na tabela vereda_jobs, a mesma usada por queue.SQL no Go. O plugin
 * cakephp/queue entrega mensagens por transportes do Enqueue; esta classe leva
 * o mesmo contrato ao banco da aplicação: atraso, limite de tentativas,
 * reserva com prazo e token, e só o token da reserva confirma, devolve ou
 * falha o job. Os instantes são milissegundos Unix.
 */
final class DatabaseQueue
{
    private const COLUMNS = 'id, queue, job, payload, state, attempts, max_attempts, available_at, reserved_by, last_error';

    public function __construct(
        private string $connection = 'default',
        private string $table = 'vereda_jobs',
    ) {
    }

    private function db(): Connection
    {
        /** @var \Cake\Database\Connection */
        return ConnectionManager::get($this->connection);
    }

    public static function now(): int
    {
        return (int)floor(microtime(true) * 1000);
    }

    private function sql(string $statement): string
    {
        return str_replace('{table}', $this->table, $statement);
    }

    /**
     * @param array<mixed> $params
     */
    private function exec(string $statement, array $params): int
    {
        return $this->db()->execute($this->sql($statement), $params)->rowCount();
    }

    public function push(string $queue, string $job, string $payload, int $availableAt, int $maxAttempts): int
    {
        $columns = '(queue, job, payload, state, attempts, max_attempts, available_at, created_at)';
        $params = [$queue, $job, $payload, 'pending', 0, $maxAttempts, $availableAt, self::now()];
        $db = $this->db();
        if ($db->getDriver() instanceof Sqlserver) {
            return (int)$db->execute(
                $this->sql("INSERT INTO {table} {$columns} OUTPUT INSERTED.id VALUES (?, ?, ?, ?, ?, ?, ?, ?)"),
                $params,
            )->fetchColumn(0);
        }
        $db->execute($this->sql("INSERT INTO {table} {$columns} VALUES (?, ?, ?, ?, ?, ?, ?, ?)"), $params);

        return (int)$db->getDriver()->lastInsertId();
    }

    /**
     * Reserva o próximo job disponível da fila, ou devolve null. Os
     * candidatos são lidos sem lock e marcados um a um por um UPDATE
     * condicional pela chave primária: só um worker vê a linha afetada, e o
     * MySQL não toma locks de intervalo. Um deadlock repete a reserva.
     *
     * @return array<string, mixed>|null
     */
    public function reserve(string $queue, string $token, int $now, int $leaseMs): ?array
    {
        for ($attempt = 0; ; $attempt++) {
            try {
                return $this->reserveOnce($queue, $token, $now, $leaseMs);
            } catch (QueryException $e) {
                if ($attempt === 4 || stripos($e->getMessage(), 'deadlock') === false) {
                    throw $e;
                }
            }
        }
    }

    /**
     * @return array<string, mixed>|null
     */
    private function reserveOnce(string $queue, string $token, int $now, int $leaseMs): ?array
    {
        $sqlserver = $this->db()->getDriver() instanceof Sqlserver;
        for ($round = 0; $round < 20; $round++) {
            $candidates = $this->db()->execute($this->sql(
                'SELECT ' . ($sqlserver ? 'TOP (5) ' : '') . 'id, state, attempts, max_attempts FROM {table} WHERE queue = ? AND ' .
                "(state = 'pending' AND available_at <= ? OR state = 'reserved' AND reserved_until <= ?) " .
                'ORDER BY available_at, id' . ($sqlserver ? '' : ' LIMIT 5'),
            ), [$queue, $now, $now])->fetchAll('num');
            if ($candidates === []) {
                return null;
            }
            foreach ($candidates as [$id, $state, $attempts, $maxAttempts]) {
                if ($state === 'reserved' && (int)$attempts >= (int)$maxAttempts) {
                    $this->exec(
                        "UPDATE {table} SET state = 'failed', last_error = 'reserva expirada sem confirmação', reserved_by = NULL, " .
                        "finished_at = ? WHERE id = ? AND state = 'reserved' AND reserved_until <= ? AND attempts >= max_attempts",
                        [$now, (int)$id, $now],
                    );
                    continue;
                }
                $won = $this->exec(
                    "UPDATE {table} SET state = 'reserved', reserved_by = ?, reserved_until = ?, attempts = attempts + 1 " .
                    "WHERE id = ? AND (state = 'pending' AND available_at <= ? OR " .
                    "state = 'reserved' AND reserved_until <= ? AND attempts < max_attempts)",
                    [$token, $now + $leaseMs, (int)$id, $now, $now],
                );
                if ($won === 1) {
                    return $this->get((int)$id);
                }
            }
        }

        return null;
    }

    public function ack(int $id, string $token): bool
    {
        return $this->exec(
            "UPDATE {table} SET state = 'done', reserved_by = NULL, finished_at = ? WHERE id = ? AND state = 'reserved' AND reserved_by = ?",
            [self::now(), $id, $token],
        ) === 1;
    }

    public function retry(int $id, string $token, int $availableAt, string $reason): bool
    {
        return $this->exec(
            "UPDATE {table} SET state = 'pending', reserved_by = NULL, reserved_until = NULL, available_at = ?, last_error = ? " .
            "WHERE id = ? AND state = 'reserved' AND reserved_by = ?",
            [$availableAt, $reason, $id, $token],
        ) === 1;
    }

    public function fail(int $id, string $token, string $reason): bool
    {
        return $this->exec(
            "UPDATE {table} SET state = 'failed', reserved_by = NULL, last_error = ?, finished_at = ? " .
            "WHERE id = ? AND state = 'reserved' AND reserved_by = ?",
            [$reason, self::now(), $id, $token],
        ) === 1;
    }

    /**
     * @return array<string, mixed>|null
     */
    public function get(int $id): ?array
    {
        $row = $this->db()->execute($this->sql('SELECT ' . self::COLUMNS . ' FROM {table} WHERE id = ?'), [$id])->fetch('assoc');

        return $row === false ? null : $this->normalize($row);
    }

    /**
     * @return list<array<string, mixed>>
     */
    public function failed(string $queue = ''): array
    {
        $query = 'SELECT ' . self::COLUMNS . " FROM {table} WHERE state = 'failed'";
        $params = [];
        if ($queue !== '') {
            $query .= ' AND queue = ?';
            $params[] = $queue;
        }
        $rows = $this->db()->execute($this->sql($query . ' ORDER BY id'), $params)->fetchAll('assoc');

        return array_map($this->normalize(...), $rows);
    }

    public function requeue(int $id): bool
    {
        return $this->exec(
            "UPDATE {table} SET state = 'pending', attempts = 0, available_at = ?, last_error = NULL, finished_at = NULL " .
            "WHERE id = ? AND state = 'failed'",
            [self::now(), $id],
        ) === 1;
    }

    public function purgeFailed(string $queue = ''): int
    {
        if ($queue === '') {
            return $this->exec("DELETE FROM {table} WHERE state = 'failed'", []);
        }

        return $this->exec("DELETE FROM {table} WHERE state = 'failed' AND queue = ?", [$queue]);
    }

    /**
     * @param array<string, mixed> $row
     * @return array<string, mixed>
     */
    private function normalize(array $row): array
    {
        foreach (['id', 'attempts', 'max_attempts', 'available_at'] as $column) {
            $row[$column] = (int)$row[$column];
        }

        return $row;
    }
}
