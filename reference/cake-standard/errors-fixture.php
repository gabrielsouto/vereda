<?php
declare(strict_types=1);
require 'vendor/autoload.php';
require 'config/bootstrap.php';
Cake\Core\Configure::write('debug', false);
$middleware = new Cake\Error\Middleware\ErrorHandlerMiddleware(['log'=>false],new App\Application(CONFIG));
$request = new Cake\Http\ServerRequest(['url'=>'/fixture']);
$failures = [
 new Cake\Http\Exception\BadRequestException('bad fixture'),
 new Cake\Http\Exception\UnauthorizedException(),
 new Cake\Http\Exception\ForbiddenException(),
 new Cake\Http\Exception\NotFoundException(),
 new Cake\Http\Exception\MethodNotAllowedException('method fixture'),
 new Cake\Http\Exception\ConflictException(),
 new Cake\Http\Exception\UnprocessableEntityException('invalid fixture'),
 new RuntimeException('private-fixture'),
 new Cake\Http\Exception\ServiceUnavailableException('private-fixture'),
];
$report=[];
foreach($failures as $failure){
 $response=$middleware->handleException($failure,$request);
 $status=$response->getStatusCode();
 $report[(string)$status]=[$status,!str_contains((string)$response->getBody(),'private-fixture')];
}
echo json_encode($report,JSON_THROW_ON_ERROR);
