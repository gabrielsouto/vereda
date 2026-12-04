<?php
declare(strict_types=1);

require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Controller\Component\FormProtectionComponent;
use Cake\Controller\ComponentRegistry;
use Cake\Controller\Controller;
use Cake\Controller\Exception\FormProtectionException;
use Cake\Core\Configure;
use Cake\Event\Event;
use Cake\Http\Response;
use Cake\Http\ServerRequest;
use Cake\Http\Session;
use Cake\View\Helper\FormHelper;
use Cake\View\View;

final class FixtureFormSession extends Session
{
    public function __construct(array $config = [])
    {
        parent::__construct($config);
        $this->_isCLI = false;
    }
}

Configure::write('debug', false);
$directory = $argv[1];
$openSession = static function (?string $id = null) use ($directory): FixtureFormSession {
    $session = FixtureFormSession::create(['defaults' => 'cake', 'ini' => [
        'session.save_path' => $directory, 'session.use_cookies' => 0,
    ]]);
    $session->id($id ?? '');
    $session->start();

    return $session;
};
$request = static function (FixtureFormSession $session, string $url, string $method, array $data = []): ServerRequest {
    return (new ServerRequest(['url' => $url, 'session' => $session]))
        ->withRequestTarget($url)->withMethod($method)->withParsedBody($data);
};
$component = static function (Controller $controller, array $extra = []): FormProtectionComponent {
    return new FormProtectionComponent(new ComponentRegistry($controller), $extra + ['unlockedFields' => ['editor.labels']]);
};

$session = $openSession();
$id = $session->id();
$controller = new Controller($request($session, '/protected', 'GET'));
$component($controller)->startup(new Event('Controller.startup', $controller));
$view = new View($controller->getRequest());
$form = new FormHelper($view);
$html = $form->create(null, ['url' => '/protected']);
$html .= $form->text('title');
$html .= $form->hidden('id', ['value' => '8']);
$html .= $form->end();
$otherHtml = $form->create(null, ['url' => '/protected']);
$otherHtml .= $form->text('notes');
$otherHtml .= $form->hidden('id', ['value' => '12']);
$otherHtml .= $form->end();
$session->close();

function formTokens(string $html): array
{
    $tokens = [];
    preg_match_all('/<input[^>]+name="(_Token\[[^\]]+\])"[^>]+value="([^"]*)"[^>]*>/', $html, $inputs, PREG_SET_ORDER);
    foreach ($inputs as [, $name, $value]) {
        $tokens[$name] = html_entity_decode($value, ENT_QUOTES, 'UTF-8');
    }
    parse_str(http_build_query($tokens), $tokenData);

    return $tokenData;
}
$tokenData = formTokens($html);
$otherTokens = formTokens($otherHtml);
$normal = ['title' => 'Pauta', 'id' => '8'] + $tokenData;
$other = ['notes' => 'Observação', 'id' => '12'];
$send = static function (string $method, string $url, array $data, ?string $sessionId, bool $custom = false) use ($openSession, $request, $component): array {
    $session = $openSession($sessionId);
    $request = $request($session, $url, $method, $data)->withParam('action', $url === '/unguarded' ? 'unguarded' : 'protected');
    $controller = new Controller($request);
    $event = new Event('Controller.startup', $controller);
    $extra = $custom ? ['validationFailureCallback' => static fn () => (new Response())
        ->withStatus(422)->withStringBody('Confira o formulário.')] : [];
    try {
        $component($controller, $extra + ['unlockedActions' => ['unguarded']])->startup($event);
        $result = $event->getResult();
        return $result instanceof Response ? [$result->getStatusCode(), (string)$result->getBody()] : [204, ''];
    } catch (FormProtectionException $exception) {
        return [$exception->getCode(), ''];
    } finally {
        $session->close();
    }
};

echo json_encode([
    'inputs' => [str_contains($html, 'name="title"'), str_contains($html, 'name="id"'), count($tokenData['_Token'] ?? []) >= 2],
    'normal' => $send('POST', '/protected', $normal, $id),
    'otherForm' => $send('POST', '/protected', $other + $otherTokens, $id),
    'crossForm' => $send('POST', '/protected', $other + $tokenData, $id),
    'unlocked' => $send('POST', '/protected', $normal + ['editor' => ['labels' => ['a', 'b']]], $id),
    'extra' => $send('POST', '/protected', $normal + ['editor' => ['owner' => '9']], $id),
    'omitted' => $send('POST', '/protected', ['id' => '8'] + $tokenData, $id),
    'locked' => $send('POST', '/protected', ['id' => '9'] + $normal, $id),
    'action' => $send('POST', '/another', $normal, $id),
    'session' => $send('POST', '/protected', $normal, null),
    'put' => $send('PUT', '/protected', $normal, $id),
    'patch' => $send('PATCH', '/protected', $normal, $id),
    'delete' => $send('DELETE', '/protected', $normal, $id),
    'missingToken' => $send('POST', '/protected', ['title' => 'Pauta', 'id' => '8'], $id),
    'unlockedAction' => $send('POST', '/unguarded', ['title' => 'Pauta'], $id),
    'failure' => $send('POST', '/protected', ['id' => '9'] + $normal, $id, custom: true),
], JSON_THROW_ON_ERROR);
