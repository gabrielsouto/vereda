<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Event\EventInterface;
use Cake\Http\Client;
use Cake\Http\Exception\NotFoundException;
use Cake\Http\Response;
use Psr\Http\Client\NetworkExceptionInterface;
use Psr\Http\Client\RequestExceptionInterface;

final class NetworkCheckController extends AppController
{
    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['index']);
    }

    public function index(string $scenario): Response
    {
        $plain = $this->fixture('VEREDA_HTTP_FIXTURE', 'http');
        $tls = $this->fixture('VEREDA_TLS_FIXTURE', 'https');
        if (!$plain || !$tls || !in_array($scenario, [
            'ok', 'unavailable', 'retry', 'redirect', 'timeout', 'certificate', 'cancel',
        ], true)) {
            throw new NotFoundException();
        }
        $canceled = $scenario === 'cancel';
        $url = $scenario === 'certificate' ? $tls . '/ok' : $plain . '/' . ($canceled ? 'ok' : $scenario);
        $client = new Client(['timeout' => 1, 'redirect' => false, 'ssl_verify_peer' => true, 'ssl_verify_host' => true]);
        $headers = ['X-Editorial-Source' => 'vereda-lab', 'X-Fixture-Run' => bin2hex(random_bytes(16))];
        for ($attempt = 1; ; $attempt++) {
            // A aplicação consulta o sinal antes de chamar o transporte síncrono.
            if ($canceled) {
                return $this->report(0, $attempt - 1, 'canceled');
            }
            $start = hrtime(true);
            try {
                $response = $client->get($url, [], ['headers' => $headers]);
            } catch (NetworkExceptionInterface | RequestExceptionInterface $error) {
                if ($scenario === 'certificate' && str_contains(strtolower($error->getMessage()), 'certificate')) {
                    return $this->report(0, $attempt, 'certificate');
                }
                if ($scenario === 'timeout' && hrtime(true) - $start >= 750_000_000) {
                    return $this->report(0, $attempt, 'timeout');
                }
                throw $error;
            }
            $status = $response->getStatusCode();
            if ($status !== 503 || $attempt >= 3) {
                return $this->report($status, $attempt, 'response', $status === 200 ? $response->getJson()['header'] : null);
            }
        }
    }

    private function fixture(string $key, string $scheme): ?string
    {
        $value = env($key);

        return is_string($value) && preg_match('#\A' . $scheme . '://127\.0\.0\.1:[0-9]{1,5}\z#', $value) ? $value : null;
    }

    private function report(int $status, int $attempts, string $outcome, ?string $header = null): Response
    {
        $body = compact('status', 'attempts', 'outcome');
        if ($header !== null && $header !== '') {
            $body['header'] = $header;
        }

        return $this->getResponse()->withType('application/json')->withStringBody(json_encode($body, JSON_THROW_ON_ERROR));
    }
}
