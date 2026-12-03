<?php
declare(strict_types=1);

namespace App\Middleware;

use Cake\Http\Response;
use Cake\Datasource\ConnectionManager;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\MiddlewareInterface;
use Psr\Http\Server\RequestHandlerInterface;
use RuntimeException;

final class ServiceRateLimitMiddleware implements MiddlewareInterface
{
    public function __construct(private string $scope, private int $limit)
    {
    }

    public function process(ServerRequestInterface $request, RequestHandlerInterface $handler): ResponseInterface
    {
        $address = $request->getServerParams()['REMOTE_ADDR'] ?? '';
        $database = (string)(ConnectionManager::getConfig('default')['database'] ?? '');
        $namespace = hash('sha256', $database . ':' . $this->scope);
        $file = fopen(TMP . 'service-rate-' . $namespace . '.json', 'c+');
        if ($file === false) {
            throw new RuntimeException('Armazenamento de cotas indisponível');
        }

        try {
            if (!flock($file, LOCK_EX)) {
                throw new RuntimeException('Não foi possível bloquear a cota');
            }
            $now = microtime(true);
            $entries = json_decode(stream_get_contents($file), true) ?: [];
            $entries = array_filter($entries, static fn(array $entry): bool => $now < $entry['end']);
            $entry = $entries[$address] ?? ['used' => 0, 'end' => $now + 60];
            if ($entry['used'] >= $this->limit) {
                return (new Response())->withStatus(429)->withType('text/plain')
                    ->withHeader('Retry-After', (string)ceil($entry['end'] - $now))
                    ->withStringBody("Limite de requisições excedido\n");
            }
            $entry['used']++;
            $entries[$address] = $entry;
            rewind($file);
            if (!ftruncate($file, 0) || fwrite($file, json_encode($entries, JSON_THROW_ON_ERROR)) === false) {
                throw new RuntimeException('Não foi possível gravar as cotas');
            }
        } finally {
            fclose($file);
        }

        return $handler->handle($request);
    }
}
