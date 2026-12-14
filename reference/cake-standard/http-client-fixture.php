<?php
declare(strict_types=1);
require 'vendor/autoload.php';
use Cake\Http\Client;

$url=$argv[1];
$client=new Client(['timeout'=>5, 'headers'=>['X-Fixture'=>'test']]);
$report=[];
$record=function($res) {
    return [$res->getStatusCode(), $res->getJson()];
};
$report['get']=$record($client->get($url.'/echo',['name'=>'a & b']));
foreach(['post','put','patch','delete','options'] as $method){
    $report[$method]=$record($client->{$method}($url.'/echo',json_encode(['n'=>7]),['type'=>'json']));
}
$report['form']=$record($client->post($url.'/form',['name'=>'a & b']));
$report['auth']=$record($client->get($url.'/auth',[],['auth'=>['username'=>'fixture','password'=>'secret']]));
$report['cookie']=$record($client->get($url.'/cookie'));
$report['cookieRead']=$record($client->get($url.'/cookie-read'));
$report['redirect']=$record($client->get($url.'/redirect',[],['redirect'=>2]));
$report['noRedirect']=$client->get($url.'/redirect',[],['redirect'=>0])->getStatusCode();
$report['gzip']=$record($client->get($url.'/gzip',[],['headers'=>['Accept-Encoding'=>'gzip']]));
$report['head']=$client->head($url.'/head')->getStatusCode();
$report['missing']=$record($client->get($url.'/missing'));
$file=fopen($argv[2],'rb');
$report['multipart']=$record($client->post($url.'/multipart',['note'=>'ok','file'=>$file]));
fclose($file);
echo json_encode($report,JSON_THROW_ON_ERROR);
