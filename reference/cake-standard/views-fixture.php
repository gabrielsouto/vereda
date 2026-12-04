<?php
declare(strict_types=1);

// Execute com o diretório de trabalho na instalação limpa do CakePHP.
require 'vendor/autoload.php';
require 'config/bootstrap.php';

$ajax = new App\View\AjaxView();
$view = new App\View\AppView();
$flash = [];
foreach (['default', 'success', 'error', 'warning', 'info'] as $kind) {
    $flash[$kind] = trim($view->element('flash/' . $kind, ['message' => '<aviso>', 'params' => []]));
}

$email = [];
foreach (['html', 'text'] as $format) {
    $mail = new App\View\AppView();
    $path = 'email/' . $format;
    $mail->setTemplatePath($path)->setLayoutPath($path)->setLayout('default');
    $mail->assign('title', 'Pauta');
    $mail->set('content', $format === 'html' ? h('Olá <equipe>') : 'Olá <equipe>');
    $email[$format] = trim($mail->render('default'));
}

Cake\Core\Configure::write('debug', false);
$middleware = new Cake\Error\Middleware\ErrorHandlerMiddleware(['log' => false], new App\Application(CONFIG));
$request = new Cake\Http\ServerRequest(['url' => '/pauta']);
$errors = [];
foreach ([new Cake\Http\Exception\BadRequestException('Pauta inválida'), new RuntimeException('detalhe privado')] as $failure) {
    $response = $middleware->handleException($failure, $request);
    $errors[$response->getStatusCode()] = (string)$response->getBody();
}

echo json_encode([
    'ajax' => trim($ajax->renderLayout('<h1>Pauta, teste!</h1>')),
    'flash' => $flash,
    'email' => $email,
    'errors' => $errors,
], JSON_THROW_ON_ERROR);
