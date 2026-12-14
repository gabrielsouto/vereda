<?php
declare(strict_types=1);

// Apenas arquivos fictícios do teste Go. O processo termina após cada caso.
require 'vendor/autoload.php';

$loader = new josegonzalez\Dotenv\Loader([$argv[1]]);
try {
    $loader->parse()->skipExisting('putenv')->putenv();
} catch (M1\Env\Exception\ParseException $error) {
    echo 'null';
    exit;
}
$values = [];
foreach ($loader->toArray() as $name => $unused) {
    $values[$name] = getenv($name);
}
echo json_encode((object)$values, JSON_THROW_ON_ERROR);
