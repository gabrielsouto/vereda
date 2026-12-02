<?php
declare(strict_types=1);

use Cake\Routing\Route\DashedRoute;
use Cake\Routing\RouteBuilder;

return function (RouteBuilder $routes): void {
    $routes->setRouteClass(DashedRoute::class);
    $routes->scope('/', function (RouteBuilder $builder): void {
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
