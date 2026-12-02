<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Controller\Controller;
use Cake\Http\Response;

/** A mesma interface local chama a API de cada implementação. */
final class TelaController extends Controller
{
    public function index(): Response
    {
        return $this->arquivo('index.html', 'text/html');
    }

    public function css(): Response
    {
        return $this->arquivo('cadastro.css', 'text/css');
    }

    public function js(): Response
    {
        return $this->arquivo('cadastro.js', 'text/javascript');
    }

    private function arquivo(string $nome, string $tipo): Response
    {
        $pasta = getenv('LIVRARIA_UI') ?: dirname(__DIR__, 4) . '/examples/livraria/cadastro/ui';
        $conteudo = file_get_contents($pasta . '/' . $nome);
        if ($conteudo === false) {
            throw new \RuntimeException('Arquivo do cadastro indisponível');
        }

        return $this->response->withHeader('Content-Type', $tipo . '; charset=utf-8')
            ->withHeader('X-Content-Type-Options', 'nosniff')->withStringBody($conteudo);
    }
}
