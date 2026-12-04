<?php
declare(strict_types=1);

namespace App\Queue;

use RuntimeException;

/**
 * Recusa o job sem novas tentativas, como Processor::REJECT. A mensagem
 * segue a do queue.ErrReject do Go.
 */
final class RejectException extends RuntimeException
{
    public function __construct(string $reason)
    {
        parent::__construct('queue: job recusado: ' . $reason);
    }
}
