<?php
declare(strict_types=1);

namespace App\Log;

/**
 * Identificador da requisição em andamento, como logging.RequestID(ctx) no Go.
 * O PHP atende uma requisição por processo, então um valor estático basta.
 */
final class RequestContext
{
    public static ?string $id = null;
}
