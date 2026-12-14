<?php
declare(strict_types=1);
require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Datasource\ConnectionManager;
use Cake\Database\Driver\Sqlite;
use Cake\ORM\TableRegistry;

ConnectionManager::drop('default');
ConnectionManager::setConfig('default',['className'=>Cake\Database\Connection::class,'driver'=>Sqlite::class,'database'=>':memory:']);
$db=ConnectionManager::get('default');
foreach ([
 'CREATE TABLE authors (id INTEGER PRIMARY KEY, code INTEGER UNIQUE, name TEXT)',
 'CREATE TABLE profiles (id INTEGER PRIMARY KEY, author_id INTEGER, bio TEXT)',
 'CREATE TABLE articles (id INTEGER PRIMARY KEY, author_id INTEGER, title TEXT)',
 'CREATE TABLE tags (id INTEGER PRIMARY KEY, title TEXT)',
 'CREATE TABLE articles_tags (article_id INTEGER, tag_id INTEGER, PRIMARY KEY(article_id,tag_id))',
 "INSERT INTO authors VALUES (1,100,'A'),(2,200,'B'),(3,300,'C')",
 "INSERT INTO profiles VALUES (1,1,'public'),(2,2,'private')",
 "INSERT INTO articles VALUES (1,1,'one'),(2,1,'two'),(3,2,'three')",
 "INSERT INTO tags VALUES (1,'a'),(2,'b'),(3,'c')",
 "INSERT INTO articles_tags VALUES (1,1),(1,2),(2,2)"
] as $sql) {$db->execute($sql);}
$locator=TableRegistry::getTableLocator();
$authors=$locator->get('Authors');
$articles=$locator->get('Articles');
$authors->hasOne('Profiles');
$authors->hasMany('Articles');
$articles->belongsTo('Authors');
$articles->belongsToMany('Tags');
$report=[];
foreach ($authors->find()->contain([
 'Profiles'=>fn($q)=>$q->where(['Profiles.bio'=>'public']),
 'Articles'=>fn($q)=>$q->orderBy(['Articles.id'=>'ASC'])->contain(['Tags'=>fn($t)=>$t->orderBy(['Tags.id'=>'ASC'])])
])->orderBy(['Authors.id'=>'ASC']) as $author) {
 $rows=[];
 foreach($author->articles as $article){
  $rows[]=['id'=>$article->id,'tags'=>array_map(fn($tag)=>$tag->title,$article->tags)];
 }
 $report[]=['id'=>$author->id,'profile'=>$author->profile?->bio,'articles'=>$rows];
}
echo json_encode($report,JSON_THROW_ON_ERROR);
