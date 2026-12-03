<?php
declare(strict_types=1);

namespace App\Middleware;

use Cake\Http\Response;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;

final class IntakeCorsMiddleware implements MiddlewareInterface
{
    private const ORIGIN = 'https://redacao.example.org';
    private const HEADERS = ['Content-Type', 'X-Request-ID'];

    public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        assert($request instanceof \Cake\Http\ServerRequest);
        $origin = $request->getHeaderLine('Origin');
        $requested = $request->getHeaderLine('Access-Control-Request-Method');
        $preflight = $request->getMethod() === 'OPTIONS' && $requested !== '';
        $headers = strtolower(trim($request->getHeaderLine('Access-Control-Request-Headers')));
        $allowed = $headers === '' || !array_diff(array_map('trim', explode(',', $headers)), array_map('strtolower', self::HEADERS));
        $vary = $preflight ? 'Origin, Access-Control-Request-Method, Access-Control-Request-Headers' : 'Origin';

        if ($origin === '' && !$preflight) {
            return $handler->handle($request)->withAddedHeader('Vary', $vary);
        }
        if (
            $origin !== self::ORIGIN ||
            ($preflight ? $requested !== 'GET' || !$allowed : $request->getMethod() !== 'GET')
        ) {
            return (new Response())->withStatus(403)->withType('text/plain')
                ->withStringBody("Origem ou preflight não permitido\n")->withAddedHeader('Vary', $vary);
        }
        $response = $preflight ? (new Response())->withStatus(204) : $handler->handle($request);
        $cors = $response->cors($request)->allowOrigin([self::ORIGIN]);
        if ($preflight) {
            $cors->allowMethods(['GET'])->allowHeaders(self::HEADERS);
        }

        return $cors->build()->withAddedHeader('Vary', $vary);
    }
}
