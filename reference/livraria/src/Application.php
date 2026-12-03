<?php
declare(strict_types=1);

namespace App;

use Cake\Cache\Cache;
use Cake\Cache\Engine\FileEngine;
use Cake\Core\Configure;
use Cake\Error\Middleware\ErrorHandlerMiddleware;
use Cake\Http\BaseApplication;
use Cake\Http\MiddlewareQueue;
use Cake\Log\Engine\ConsoleLog;
use Cake\Log\Log;
use Cake\Routing\Middleware\RoutingMiddleware;
use Cake\Routing\RouteBuilder;
use Cake\Routing\Router;

final class Application extends BaseApplication
{
    public function bootstrap(): void
    {
        Configure::write('debug', false);
        Configure::write('App', ['namespace' => 'App', 'encoding' => 'UTF-8']);
        Log::setConfig('error', ['className' => ConsoleLog::class, 'stream' => 'php://stderr', 'levels' => ['error']]);
        Router::reload();
        Cache::setConfig('_cake_core_', [
            'className' => FileEngine::class,
            'path' => sys_get_temp_dir(),
            'prefix' => 'vereda_livraria_core_',
        ]);
        require dirname(__DIR__) . '/config/app.php';
    }

    public function middleware(MiddlewareQueue $queue): MiddlewareQueue
    {
        return $queue
            ->add(new ErrorHandlerMiddleware(['log' => true]))
            ->add(new RoutingMiddleware($this));
    }

    public function routes(RouteBuilder $routes): void
    {
        $routes->get('/', 'Tela::index');
        $routes->get('/cadastro.css', 'Tela::css');
        $routes->get('/cadastro.js', 'Tela::js');
        $routes->get('/livros', 'Livros::index');
        $routes->get('/funcionarios', 'Funcionarios::index');
        $routes->get('/pedidos/{id}', 'Pedidos::view')->setPass(['id']);
        $routes->get('/pedidos/{id}/grafo', 'PedidoGrafos::view')->setPass(['id']);
        $routes->put('/pedidos/{id}/grafo', 'PedidoGrafos::edit')->setPass(['id']);
        $routes->get('/relatorios/livros-por-editora', 'Relatorios::livrosPorEditora');
        $routes->get('/relatorios/precos-por-editora', 'Relatorios::precosPorEditora');
        $routes->get('/relatorios/movimentos-por-cliente', 'Movimentos::index');
        $routes->get('/tarifas/{editora}/{data}', 'Tarifas::registro')->setPass(['editora', 'data']);
        $routes->put('/tarifas/{editora}/{data}', 'Tarifas::registro')->setPass(['editora', 'data']);
        $routes->post('/tarifas/lote', 'Tarifas::lote');
        $routes->get('/api/catalogo', 'Cadastro::catalogo');
        $routes->get('/api/{nome}', 'Cadastro::recurso')->setPass(['nome']);
        $routes->get('/api/{nome}/{id}', 'Cadastro::recurso')->setPass(['nome', 'id']);
        $routes->get('/api/{nome}/{id}/relacoes/{relacao}', 'Cadastro::recurso')->setPass(['nome', 'id', 'relacao']);
        $routes->post('/api/{nome}', 'Cadastro::recurso')->setPass(['nome']);
        $routes->put('/api/{nome}/{id}', 'Cadastro::recurso')->setPass(['nome', 'id']);
        $routes->delete('/api/{nome}/{id}', 'Cadastro::recurso')->setPass(['nome', 'id']);
    }
}
