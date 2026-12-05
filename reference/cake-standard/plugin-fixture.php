<?php
declare(strict_types=1);

require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Core\BasePlugin;
use Cake\Core\Plugin;
use Cake\Http\Response;
use Cake\Http\ServerRequest;
use Cake\Routing\Middleware\AssetMiddleware;
use Cake\Routing\RouteBuilder;
use Cake\Routing\Router;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;

$app = new App\Application(CONFIG);
$app->addPlugin(new BasePlugin(['name' => 'Core']));
$app->addPlugin(new class (['name' => 'Reports', 'path' => $argv[1] . DIRECTORY_SEPARATOR]) extends BasePlugin {
    public function routes(RouteBuilder $routes): void
    {
        $routes->plugin('Reports', ['path' => '/reports'], static function (RouteBuilder $group): void {
            $group->get('/summary', ['controller' => 'Reports', 'action' => 'summary']);
        });
    }
});
$app->pluginRoutes(Router::createRouteBuilder('/'));
$route = Router::parseRequest(new ServerRequest(['url' => '/reports/summary', 'environment' => ['REQUEST_METHOD' => 'GET']]));
Plugin::setCollection($app->getPlugins());
$assets = new AssetMiddleware();
$fallback = new class implements RequestHandlerInterface {
    public function handle(ServerRequestInterface $request): ResponseInterface
    {
        return (new Response())->withStatus(404);
    }
};
$asset = $assets->process(new ServerRequest(['url' => '/reports/fixture.css']), $fallback);
$missing = $assets->process(new ServerRequest(['url' => '/reports/missing.css']), $fallback);
echo json_encode([
    'plugins' => [$app->getPlugins()->get('Core')->getName(), $route['plugin']],
    'path' => '/reports/summary',
    'asset' => ['status' => $asset->getStatusCode(), 'body' => (string)$asset->getBody(), 'missing' => $missing->getStatusCode()],
], JSON_THROW_ON_ERROR);
