<?php
declare(strict_types=1);

require 'vendor/autoload.php';

use Cake\Collection\Collection;

$numbers = [3, 1, 2, 1, 4, 5];
$rows = [
    ['name' => 'a', 'team' => 'red', 'score' => 2],
    ['name' => 'b', 'team' => 'blue', 'score' => 1],
    ['name' => 'c', 'team' => 'red', 'score' => 2],
];
$c = fn(array $values) => new Collection($values);
$odd = fn(int $v) => $v % 2 !== 0;
$positive = fn(int $v) => $v > 0;

$tree = [
    ['id'=>1,'parent'=>null],
    ['id'=>2,'parent'=>1],
    ['id'=>3,'parent'=>1],
    ['id'=>4,'parent'=>2],
];
$nested = $c($tree)->nest('id', 'parent')->toList();
echo json_encode([
    'filter' => $c($numbers)->filter($odd)->toList(),
    'reject' => $c($numbers)->reject($odd)->toList(),
    'unique' => $c($numbers)->skip(1)->unique()->toList(),
    'chunk' => $c($numbers)->chunk(4)->toList(),
    'append' => $c($numbers)->take(1)->append([7])->toList(),
    'flat' => $c([[1, 2], [], [3]])->unfold()->toList(),
    'sorted' => $c($rows)->sortBy('score', SORT_ASC, SORT_NUMERIC)->toList(),
    'group' => $c($rows)->groupBy('team')->toArray(),
    'index' => $c($rows)->indexBy('team')->toArray(),
    'combine' => $c($rows)->combine('team', 'name')->toArray(),
    'countBy' => $c($rows)->countBy('team')->toArray(),
    'sum' => $c($numbers)->sumOf(),
    'avg' => $c($numbers)->avg(),
    'median' => $c($numbers)->median(),
    'emptyAvg' => $c([])->avg(),
    'emptyMedian' => $c([])->median(),
    'first' => $c($numbers)->first(),
    'last' => $c($numbers)->last(),
    'every' => $c($numbers)->every($positive),
    'any' => $c($numbers)->any($odd),
    'emptyEvery' => $c([])->every($positive),
    'emptyAny' => $c([])->any($positive),
    'contains' => $c($numbers)->contains(4),
    'tail' => $c($numbers)->takeLast(3)->toList(),
    'stop' => $c($numbers)->stopWhen(fn($n)=>$n===4)->toList(),
    'firstMatch' => $c($rows)->firstMatch(['team'=>'red']),
    'min' => $c($rows)->min('score'),
    'max' => $c($rows)->max('score'),
    'emptyFirst' => $c([])->first(),
    'emptyLast' => $c([])->last(),
    'count' => $c($numbers)->count(),
    'transpose' => $c([[1,2,3],[4,5,6]])->transpose()->toList(),
    'nestedPre' => $c($nested)->listNested('desc')->extract('id')->toList(),
    'nestedPost' => $c($nested)->listNested('asc')->extract('id')->toList(),
    'nestedLeaves' => $c($nested)->listNested('leaves')->extract('id')->toList(),
    'buffered' => (function() use ($c,$numbers) { $b=$c($numbers)->buffered(); return [$b->toList(),$b->toList()]; })(),
    'zip' => $c([1, 2, 3])->zip([10, 20])->toList(),
    'zipWith' => $c([1, 2, 3])->zipWith([10, 20], fn(int $a, int $b) => $a + $b)->toList(),
], JSON_THROW_ON_ERROR);
