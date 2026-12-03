<?php
declare(strict_types=1);

namespace App\Middleware;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;

final class RequestDiagnosticsMiddleware implements MiddlewareInterface
{
    public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        $id = bin2hex(random_bytes(16));
        $response = $handler->handle($request->withAttribute('request_id', $id));

        return $response->withHeader('X-Request-ID', $id)->withHeader(
            'Content-Security-Policy',
            "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'",
        );
    }
}
