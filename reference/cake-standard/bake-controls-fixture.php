<?php
declare(strict_types=1);

// Saída do FormHelper para os campos que o bake gera com control(), por
// tipo de coluna. Execute com o diretório de trabalho na instalação limpa
// do CakePHP. O contexto é um ArrayContext com o esquema e a obrigatoriedade
// que o validador gerado pelo bake produz.
require 'vendor/autoload.php';
require 'config/bootstrap.php';

$view = new App\View\AppView();
$context = [
    'schema' => [
        'title' => ['type' => 'string', 'length' => 40, 'null' => false],
        'subtitle' => ['type' => 'string', 'length' => 100, 'null' => true],
        'notes' => ['type' => 'text', 'null' => true],
        'body' => ['type' => 'text', 'null' => false],
        'featured' => ['type' => 'boolean', 'null' => false, 'default' => false],
        'position' => ['type' => 'integer', 'null' => true],
        'rank' => ['type' => 'integer', 'null' => false],
    ],
    'required' => ['title' => true, 'body' => true, 'rank' => true],
];
$out = [];
foreach (['empty' => [], 'filled' => ['title' => 'Pauta', 'subtitle' => 'Sub', 'notes' => 'Nota <b>', 'body' => 'Corpo',
    'featured' => '1', 'position' => '3', 'rank' => '2']] as $case => $data) {
    $request = new Cake\Http\ServerRequest(['post' => $data]);
    $view->setRequest($request);
    $view->Form->create($context);
    foreach (array_keys($context['schema']) as $field) {
        $out[$case][$field] = $view->Form->control($field);
    }
    $view->Form->end();
}
echo json_encode($out, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE);
