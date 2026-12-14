<?php
declare(strict_types=1);

use Cake\Datasource\ConnectionManager;
use Cake\ORM\Behavior\Translate\EavStrategy;
use Cake\Database\Driver\Sqlite;
use Cake\ORM\TableRegistry;

require 'vendor/autoload.php';
require 'config/bootstrap.php';

// Todas as tabelas da estratégia EAV usam a mesma conexão descartável.
ConnectionManager::drop('default');
ConnectionManager::setConfig('default', ['className' => Cake\Database\Connection::class, 'driver' => Sqlite::class, 'database' => ':memory:']);
$db = ConnectionManager::get('default');
$db->execute('CREATE TABLE articles (id INTEGER PRIMARY KEY, title TEXT, body TEXT, notes TEXT)');
$db->execute("INSERT INTO articles VALUES (7, 'Brief', 'Body', 'Notes')");
$db->execute('CREATE TABLE i18n (id INTEGER PRIMARY KEY, locale TEXT, model TEXT, foreign_key INTEGER, field TEXT, content TEXT)');
$db->execute("INSERT INTO i18n (locale,model,foreign_key,field,content) VALUES
    ('pt_BR','Articles',7,'title','Pauta'), ('pt_BR','Articles',7,'body',''),
    ('pt_BR','Articles',7,'notes',NULL), ('pt_BR','Articles',8,'title','Outra'),
    ('pt_BR','Tags',7,'title','Tag'), ('en_US','Articles',7,'title','Ignorar')");
$locator = TableRegistry::getTableLocator();
$articles = $locator->get('Articles', ['connection' => $db]);
$articles->addBehavior('Translate', ['strategyClass' => EavStrategy::class, 'fields' => ['title', 'body', 'notes'], 'defaultLocale' => 'en_US']);
foreach (['pt_BR', 'en_US', 'fr_FR'] as $locale) {
    $articles->getBehavior('Translate')->setLocale($locale);
    $result[$locale] = $articles->get(7)->extract(['title', 'body', 'notes']);
}
echo json_encode($result, JSON_THROW_ON_ERROR);
