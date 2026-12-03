<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Controller\Controller;
use Cake\Http\Response;
use JsonException;
use stdClass;

abstract class EdicaoController extends Controller
{
    protected function escrita(): bool
    {
        return getenv('LIVRARIA_ESCRITA') === '1';
    }

    protected function mesmaOrigem(): bool
    {
        $site = $this->request->getHeaderLine('Sec-Fetch-Site');
        if ($site !== '') {
            return $site === 'same-origin' || $site === 'none';
        }
        $origin = $this->request->getHeaderLine('Origin');
        $uri = $this->request->getUri();

        return $origin === '' || $origin === $uri->getScheme() . '://' . $uri->getAuthority();
    }

    protected function falha(int $status, string $mensagem): Response
    {
        return $this->json($status, ['error' => $mensagem]);
    }

    protected function json(int $status, mixed $valor): Response
    {
        return $this->response->withStatus($status)->withType('json')
            ->withStringBody(json_encode($valor, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
    }

    protected function entrada(): ?stdClass
    {
        try {
            $body = $this->request->getBody()->read(1048577);
            $input = strlen($body) <= 1048576 ? json_decode($body, false, 512, JSON_THROW_ON_ERROR) : null;

            return $input instanceof stdClass ? $input : null;
        } catch (JsonException) {
            return null;
        }
    }
}
