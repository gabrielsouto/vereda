<?php
declare(strict_types=1);

namespace App\Job;

use App\Queue\JobInterface;
use App\Queue\RejectException;
use RuntimeException;

/**
 * Acrescenta "label worker" ao arquivo depois da pausa, como o job
 * journal.append do console Go. Até a tentativa "fail", falha de propósito.
 */
final class JournalAppendJob implements JobInterface
{
    public function __construct(private string $worker)
    {
    }

    public function execute(array $payload, array $job): void
    {
        if ($job['attempts'] <= (int)($payload['fail'] ?? 0)) {
            throw new RuntimeException(sprintf('falha simulada na tentativa %d', $job['attempts']));
        }
        $file = (string)($payload['file'] ?? '');
        if ($file === '') {
            throw new RejectException('payload sem file');
        }
        usleep((int)($payload['pause_ms'] ?? 0) * 1000);
        file_put_contents($file, ($payload['label'] ?? '') . ' ' . $this->worker . "\n", FILE_APPEND | LOCK_EX);
    }
}
