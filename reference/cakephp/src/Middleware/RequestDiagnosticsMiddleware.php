<?php
declare(strict_types=1);

namespace App\Middleware;

use App\Log\RequestContext;
use Cake\Log\Log;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;

final class RequestDiagnosticsMiddleware implements MiddlewareInterface
{
    public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        $id = bin2hex(random_bytes(16));
        RequestContext::$id = $id;
        try {
            $response = $handler->handle($request->withAttribute('request_id', $id));
            $uri = $request->getUri();
            Log::info(sprintf(
                'requisição HTTP method=%s path=%s query="%s" status=%d',
                $request->getMethod(),
                $uri->getPath(),
                $uri->getQuery(),
                $response->getStatusCode(),
            ), ['scope' => ['request']]);
        } finally {
            RequestContext::$id = null;
        }

        return $response->withHeader('X-Request-ID', $id)->withHeader(
            'Content-Security-Policy',
            "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'",
        );
    }
}
