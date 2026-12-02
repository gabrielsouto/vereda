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
        $builder->get('/articles/{slug}', 'Articles::view')->setPass(['slug']);
        $builder->connect('/', ['controller' => 'Pages', 'action' => 'display', 'home']);
        $builder->connect('/pages/*', 'Pages::display');
        $builder->fallbacks();
    });
};
