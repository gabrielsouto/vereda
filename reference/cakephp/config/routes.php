<?php
declare(strict_types=1);

use Cake\Routing\Route\DashedRoute;
use Cake\Routing\RouteBuilder;

return function (RouteBuilder $routes): void {
    $routes->setRouteClass(DashedRoute::class);
    $routes->scope('/api', ['_namePrefix' => 'api:'], function (RouteBuilder $api): void {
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
        $builder->get('/categories', 'Categories::index');
        $builder->get('/categories/{id}/path', 'Categories::path')->setPass(['id']);
        $builder->get('/categories/{id}/descendants', 'Categories::descendants')->setPass(['id']);
        $builder->post('/categories', 'Categories::add');
        $builder->post('/categories/move', 'Categories::move');
        $builder->get('/article-translations/{slug}', 'Translations::view')->setPass(['slug']);
        $builder->post('/article-translations', 'Translations::save');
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
