<?php
declare(strict_types=1);

// Renderiza no TwigView do CakePHP 5.4.5 os filtros e funções que o Vereda
// oferece aos templates Go e imprime o resultado de cada caso em JSON.
require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\TwigView\View\TwigView;

$cases = [
    'upper' => '{{ "olá mundo"|upper }}',
    'lower' => '{{ "OLÁ Mundo"|lower }}',
    'capitalize' => '{{ "hello WORLD"|capitalize }}',
    'title' => '{{ "hello big world"|title }}',
    'trim' => '{{ "  meio  "|trim }}',
    'length_string' => '{{ "olá"|length }}',
    'length_list' => '{{ ["a", "b", "c"]|length }}',
    'default_empty' => '{{ ""|default("n/a") }}',
    'default_set' => '{{ "x"|default("n/a") }}',
    'join' => '{{ ["a", "b", "c"]|join(", ") }}',
    'first' => '{{ ["a", "b", "c"]|first }}',
    'last' => '{{ ["a", "b", "c"]|last }}',
    'reverse' => '{{ "abc"|reverse }}',
    'replace' => '{{ "Olá NOME, bem-vindo"|replace({"NOME": "Lia"}) }}',
    'nl2br' => '{{ "a\nb"|nl2br }}',
    'striptags' => '{{ "<p>Oi <b>você</b></p>"|striptags }}',
    'json_encode' => '{{ {"a": 1, "b": "x"}|json_encode|raw }}',
    'number_format' => '{{ 1234.5|number_format(2, ",", ".") }}',
    'abs' => '{{ (-3)|abs }}',
    'round' => '{{ 2.567|round(2) }}',
    'escape' => '{{ "<b>&</b>" }}',
    'raw' => '{{ "<b>ok</b>"|raw }}',
    'pluralize' => '{{ "person"|pluralize }}',
    'singularize' => '{{ "articles"|singularize }}',
    'camelize' => '{{ "user_profile"|camelize }}',
    'underscore' => '{{ "UserProfile"|underscore }}',
    'humanize' => '{{ "posts_tags"|humanize }}',
    'dasherize' => '{{ "UserProfile"|dasherize }}',
    'tableize' => '{{ "UserProfile"|tableize }}',
    'classify' => '{{ "user_profiles"|classify }}',
    'variable' => '{{ "user_profile"|variable }}',
    'slug' => '{{ "Olá, Mundo Novo!"|slug }}',
    'truncate' => '{{ "The quick brown fox jumps"|truncate(12) }}',
    'tail' => '{{ "The quick brown fox jumps"|tail(12) }}',
    'toList' => '{{ ["a", "b", "c"]|toList }}',
    'toReadableSize' => '{{ 1536|toReadableSize }}',
    'toPercentage' => '{{ 45.678|toPercentage }}',
    'sprintf' => '{{ sprintf("%s=%d", "n", 7) }}',
    'translate' => '{{ __("Welcome {0}", "Lia") }}',
];
$view = new TwigView();
$twig = $view->getTwig();
$out = [];
foreach ($cases as $name => $source) {
    $out[$name] = $twig->createTemplate($source)->render([]);
}
echo json_encode($out, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES);
