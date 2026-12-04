<?php
declare(strict_types=1);

use App\Middleware\IntakeCorsMiddleware;
use App\Middleware\ServiceRateLimitMiddleware;
use Cake\Http\Middleware\HttpsEnforcerMiddleware;
use Cake\Routing\Route\DashedRoute;
use Cake\Routing\RouteBuilder;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;

return function (RouteBuilder $routes): void {
    $routes->setRouteClass(DashedRoute::class);
    if (env('VEREDA_HTTP_DIAGNOSTICS') === '1') {
        $routes->scope('/diagnostics', function (RouteBuilder $diagnostics): void {
            $enforcer = new HttpsEnforcerMiddleware([
                'disableOnDebug' => false,
                'statusCode' => 308,
                'hsts' => ['maxAge' => 86400],
            ]);
            $diagnostics->registerMiddleware('diagnosticsHttps', static function (
                ServerRequestInterface $request,
                RequestHandlerInterface $handler,
            ) use ($enforcer): ResponseInterface {
                $uri = $request->getUri()->withHost('cms.example.org')->withPort(null);

                return $enforcer->process($request->withUri($uri, true), $handler);
            });
            $diagnostics->scope('/secure', function (RouteBuilder $secure): void {
                $secure->applyMiddleware('diagnosticsHttps');
                $secure->connect('', 'Diagnostics::secure')->setMethods(['GET', 'POST']);
            });
            $diagnostics->get('/profile', 'Diagnostics::profile');
            $diagnostics->get('/{scenario}', 'Diagnostics::index')->setPass(['scenario']);
        });
    }
    $routes->scope('/service', function (RouteBuilder $service): void {
        $service->registerMiddleware('intakeCors', new IntakeCorsMiddleware());
        $service->registerMiddleware('intakeRate', new ServiceRateLimitMiddleware('intake', 2));
        $service->registerMiddleware('catalogRate', new ServiceRateLimitMiddleware('catalog', 4));
        $service->post('/intake/upload', 'HttpPolicies::upload');
        $service->scope('/intake', function (RouteBuilder $intake): void {
            $intake->applyMiddleware('intakeCors', 'intakeRate');
            $intake->connect('/status', ['controller' => 'HttpPolicies', 'action' => 'status', 'scope' => 'intake'])
                ->setMethods(['GET', 'HEAD', 'OPTIONS']);
        });
        $service->scope('/catalog', function (RouteBuilder $catalog): void {
            $catalog->applyMiddleware('catalogRate');
            $catalog->connect('/status', ['controller' => 'HttpPolicies', 'action' => 'status', 'scope' => 'catalog'])
                ->setMethods(['GET', 'HEAD']);
        });
    });
    $routes->scope('/api', ['_namePrefix' => 'api:'], function (RouteBuilder $api): void {
        $api->get('/access/articles', 'ArticleAccess::index');
        $api->get('/access/articles/{id}', 'ArticleAccess::view')->setPass(['id']);
        $api->resources('Articles', [
            'only' => ['index'], 'actions' => ['index' => 'resourceIndex'],
            'connectOptions' => ['_name' => 'articles:index'],
        ]);
        $api->resources('Articles', [
            'only' => ['view'], 'actions' => ['view' => 'resourceView'],
            'connectOptions' => ['_name' => 'articles:view'],
        ], function (RouteBuilder $article): void {
            $article->resources('Tags', [
                'only' => ['view'], 'actions' => ['view' => 'resourceView'],
                'connectOptions' => ['_name' => 'articles:tags:view'],
            ]);
        });
        $api->connect('/articles/{id}', ['controller' => 'Articles', 'action' => 'resourceOptions', '_method' => 'OPTIONS']);
    });
    $routes->prefix('Admin', ['_namePrefix' => 'admin:'], function (RouteBuilder $admin): void {
        $admin->get('/', 'Articles::home', 'home');
        $admin->scope('/articles', ['_namePrefix' => 'articles:'], function (RouteBuilder $articles): void {
            $articles->get('/', 'Articles::index', 'index');
            $articles->get('/{slug}', 'Articles::view', 'view')->setPass(['slug']);
        });
    });
    $routes->scope('/', function (RouteBuilder $builder): void {
        $builder->connect('/journal/{page}', 'Journal::display')->setMethods(['GET', 'HEAD'])->setPass(['page']);
        $builder->connect('/journal-preview/{page}', 'Journal::preview')->setMethods(['GET', 'HEAD'])->setPass(['page']);
        $builder->connect('/reading-room/inicio', 'ReadingRoom::index')->setMethods(['GET', 'HEAD']);
        $builder->connect('/reading-room/caderno', 'ReadingRoom::notebook')->setMethods(['GET', 'HEAD']);
        $builder->connect('/utility-catalog', 'UtilityCatalog::index')->setMethods(['GET', 'HEAD']);
        $builder->get('/edition-links', 'Editions::links');
        $builder->scope('/portal', ['_namePrefix' => 'editions:'], function (RouteBuilder $editions): void {
            $pattern = ['id' => '[1-9][0-9]{0,17}'];
            $editions->get('/edicoes/{id}', 'Editions::view', 'json')
                ->setHost('revista.example.org')->setPatterns($pattern)->setExtensions(['json', 'txt'])->setPass(['id']);
            $editions->get('/edicoes/{id}', 'Editions::view', 'archive')
                ->setHost('arquivo.example.org')->setPatterns($pattern)->setExtensions(['json'])->setPass(['id']);
            $editions->get('/previas/{id}', 'Editions::preview', 'preview')
                ->setPatterns($pattern)->setExtensions(['json'])->setPass(['id']);
        });
        $builder->scope('/portal/catalogo', ['_namePrefix' => 'catalog:'], function (RouteBuilder $catalog): void {
            $catalog->connect('', 'PortalCatalog::index', ['_name' => 'home'])->setMethods(['GET', 'HEAD']);
            $catalog->connect('/{id}', 'PortalCatalog::article', ['_name' => 'article'])
                ->setMethods(['GET', 'HEAD'])->setPatterns(['id' => '[1-9][0-9]{0,17}'])
                ->setExtensions(['json', 'xml'])->setPass(['id']);
        });
        $builder->connect('/contact', 'Contacts::index')->setMethods(['GET', 'HEAD', 'POST']);
        foreach (['main' => '/categories', 'archive' => '/archive/categories'] as $catalog => $path) {
            $target = ['controller' => 'Categories', 'catalog' => $catalog];
            $builder->get($path, $target + ['action' => 'index']);
            $builder->get($path . '/verify', $target + ['action' => 'verify']);
            $builder->get($path . '/{id}/path', $target + ['action' => 'path'])->setPass(['id']);
            $builder->get($path . '/{id}/descendants', $target + ['action' => 'descendants'])->setPass(['id']);
            $builder->post($path, $target + ['action' => 'add']);
            foreach (['move', 'reorder', 'remove', 'recover'] as $action) {
                $builder->post($path . '/' . $action, $target + ['action' => $action]);
            }
        }
        $builder->get('/article-translations/{slug}', 'Translations::view')->setPass(['slug']);
        $builder->post('/article-translations', 'Translations::save');
        $builder->post('/article-events', 'ArticleEvents::run');
        $builder->get('/article-catalog', 'ArticleCatalog::index');
        $builder->get('/article-collections', 'ArticleCollections::index');
        $builder->get('/editorial-summary', 'EditorialSummary::index');
        $builder->get('/network-check/{scenario}', 'NetworkCheck::index')->setPass(['scenario']);
        $builder->post('/article-validation/create', 'ArticleValidation::create');
        $builder->post('/article-validation/edit/{slug}', 'ArticleValidation::edit')->setPass(['slug']);
        $builder->post('/article-validation/import', 'ArticleValidation::import');
        $builder->get('/editorial-notes/{id}', 'EditorialNotes::view')->setPass(['id']);
        $builder->post('/editorial-notes', 'EditorialNotes::add');
        $builder->post('/editorial-notes/edit', 'EditorialNotes::edit');
        $builder->post('/editorial-notes/touch', 'EditorialNotes::touch');
        $builder->post('/editorial-notes/delete', 'EditorialNotes::delete');
        $builder->get('/articles', 'Articles::index');
        $builder->post('/articles', 'Articles::add');
        $builder->connect('/articles/add', 'Articles::add')->setMethods(['GET', 'POST']);
        $builder->connect('/articles/edit/{slug}', 'Articles::edit', ['_name' => 'articles:edit'])
            ->setPass(['slug'])->setMethods(['GET', 'POST', 'PUT']);
        $builder->connect('/articles/tagged/*', 'Articles::tags')->setMethods(['GET']);
        $builder->connect('/articles/delete/{slug}', 'Articles::delete', ['_name' => 'articles:delete'])
            ->setPass(['slug'])->setMethods(['POST', 'DELETE']);
        $builder->get('/articles/{slug}', 'Articles::view', 'articles:view')->setPass(['slug']);
        $builder->connect('/', ['controller' => 'Pages', 'action' => 'display', 'home']);
        $builder->connect('/pages/*', 'Pages::display');
        $builder->fallbacks();
    });
};
