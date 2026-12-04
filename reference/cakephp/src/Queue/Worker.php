<?php
declare(strict_types=1);

namespace App\Queue;

use Throwable;

/**
 * Reserva e executa jobs de uma fila, como o worker do cakephp/queue. Uma
 * exceção faz o job voltar à fila depois de retryDelay, até o limite de
 * tentativas; RejectException falha o job na hora, como Processor::REJECT.
 * Se a reserva venceu e outro worker retomou o job, o desfecho é "lost".
 */
final class Worker
{
    /**
     * @param array<string, \App\Queue\JobInterface> $handlers
     */
    public function __construct(
        private DatabaseQueue $queue,
        private array $handlers,
        private string $queueName = 'default',
        private string $name = 'cake',
        private int $leaseMs = 60000,
        private int $retryDelayMs = 0,
    ) {
    }

    /**
     * @return array{result: string, job: array<string, mixed>}|null
     */
    public function runOnce(): ?array
    {
        $token = $this->name . ':' . bin2hex(random_bytes(8));
        $job = $this->queue->reserve($this->queueName, $token, DatabaseQueue::now(), $this->leaseMs);
        if ($job === null) {
            return null;
        }
        $error = null;
        $handler = $this->handlers[$job['job']] ?? null;
        try {
            if ($handler === null) {
                throw new RejectException(sprintf('job "%s" sem handler', $job['job']));
            }
            $handler->execute((array)json_decode((string)$job['payload'], true), $job);
        } catch (Throwable $e) {
            $error = $e;
        }
        if ($error === null) {
            $result = 'acked';
            $kept = $this->queue->ack($job['id'], $token);
        } elseif ($error instanceof RejectException || $job['attempts'] >= $job['max_attempts']) {
            $result = 'failed';
            $kept = $this->queue->fail($job['id'], $token, $error->getMessage());
        } else {
            $result = 'retry';
            $kept = $this->queue->retry($job['id'], $token, DatabaseQueue::now() + $this->retryDelayMs, $error->getMessage());
        }

        return ['result' => $kept ? $result : 'lost', 'job' => $job];
    }

    /**
     * Executa jobs até --max-jobs ou --max-runtime. Com os dois zerados,
     * para quando a fila não tem job disponível.
     *
     * @param callable(array{result: string, job: array<string, mixed>}): void $report
     */
    public function run(int $maxJobs, int $maxRuntimeMs, int $sleepMs, callable $report): void
    {
        $start = DatabaseQueue::now();
        $done = 0;
        while ($maxJobs === 0 || $done < $maxJobs) {
            if ($maxRuntimeMs > 0 && DatabaseQueue::now() - $start >= $maxRuntimeMs) {
                return;
            }
            $outcome = $this->runOnce();
            if ($outcome === null) {
                if ($maxJobs === 0 && $maxRuntimeMs === 0) {
                    return;
                }
                usleep(max($sleepMs, 1) * 1000);
                continue;
            }
            $done++;
            $report($outcome);
        }
    }
}
