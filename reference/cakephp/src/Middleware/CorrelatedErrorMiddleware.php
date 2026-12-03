<?php
declare(strict_types=1);

namespace App\Middleware;

use Cake\Error\Middleware\ErrorHandlerMiddleware;
use Cake\Http\Exception\BadRequestException;
use Cake\Http\Exception\ConflictException;
use Cake\Http\Exception\NotFoundException;
use Cake\Http\Exception\ServiceUnavailableException;
use Cake\Http\HeaderUtility;
use Cake\Http\Response;
use Cake\Log\Log;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Throwable;

final class CorrelatedErrorMiddleware extends ErrorHandlerMiddleware
{
    public function handleException(Throwable $exception, ServerRequestInterface $request): ResponseInterface
    {
        $id = (string)$request->getAttribute('request_id');
        $params = $request->getAttribute('params', []);
        $diagnostic = env('VEREDA_HTTP_DIAGNOSTICS') === '1' && ($params['controller'] ?? '') === 'Diagnostics';
        if (!$diagnostic) {
            Log::warning('falha HTTP request_id=' . $id . ' path=' . $request->getUri()->getPath());

            return parent::handleException($exception, $request);
        }
        [$status, $message] = match (true) {
            $exception instanceof ConflictException => [409, 'A revisão já foi encerrada.'],
            $exception instanceof BadRequestException => [400, 'Use HTTPS'],
            $exception instanceof NotFoundException => [404, 'Recurso não encontrado'],
            $exception instanceof ServiceUnavailableException => [503, 'Erro interno'],
            default => [500, 'Erro interno'],
        };
        Log::write($status >= 500 ? 'error' : 'warning', sprintf(
            'falha HTTP request_id=%s status=%d path=%s erro=%s',
            $id,
            $status,
            $request->getUri()->getPath(),
            $exception->getMessage(),
        ));

        $response = (new Response())->withStatus($status)->withHeader('Cache-Control', 'private, no-store');
        if (self::wantsJson($request)) {
            return $response->withType('application/json')->withStringBody(json_encode(
                ['error' => $message],
                JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR,
            ));
        }
        $output = '<!DOCTYPE html><html lang="pt-BR"><meta charset="utf-8"><title>' . h($message)
            . '</title><main><h1>' . h($message) . '</h1><p>Referência da requisição <code>' . h($id) . '</code></p></main></html>';

        return $response->withType('text/html')->withStringBody($output);
    }

    public static function wantsJson(ServerRequestInterface $request): bool
    {
        $groups = HeaderUtility::parseAccept($request->getHeaderLine('Accept'));
        $preferred = reset($groups) ?: [];
        if (array_intersect($preferred, ['text/html', 'application/xhtml+xml'])) {
            return in_array('application/json', $preferred, true);
        }
        foreach ($groups as $group) {
            if (in_array('application/json', $group, true)) {
                return true;
            }
        }

        return false;
    }
}
