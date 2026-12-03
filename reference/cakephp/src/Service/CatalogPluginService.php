<?php
declare(strict_types=1);

namespace App\Service;

use Cake\Core\Retry\CommandRetry;
use Cake\Core\Retry\RetryStrategyInterface;
use Exception;
use RuntimeException;

final class CatalogPluginService
{
    public int $attempts = 0;

    /** @var list<string> */
    public array $phases = [];

    public function __construct(public readonly string $label, private readonly int $maxAttempts)
    {
    }

    public function bootstrap(): void
    {
        $this->phases[] = 'bootstrap';
        $temporary = new RuntimeException('catálogo de demonstração ainda não aquecido');
        $strategy = new class ($temporary) implements RetryStrategyInterface {
            public function __construct(private readonly Exception $temporary)
            {
            }

            public function shouldRetry(Exception $exception, int $retryCount): bool
            {
                return $exception === $this->temporary;
            }
        };
        $retry = new CommandRetry($strategy, $this->maxAttempts - 1);
        $retry->run(function () use ($temporary): void {
            if (++$this->attempts === 1) {
                throw $temporary;
            }
        });
    }
}
