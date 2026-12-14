<?php
declare(strict_types=1);
require 'vendor/autoload.php';
require 'config/bootstrap.php';

use Cake\Command\PluginLoadCommand;
use Cake\Command\PluginUnloadCommand;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOutput;
use Cake\Core\Configure;
use Cake\Core\Plugin;

$root=$argv[1];
mkdir($root.'/Fixture',0755,true);
Configure::write('App.paths.plugins', [$root.'/']);
Configure::write('plugins.Fixture',$root.'/Fixture/');
$path=$root.'/plugins.php';
file_put_contents($path,'<?php return [];');
$load=new class($path) extends PluginLoadCommand {
    public function __construct(string $path) { parent::__construct(); $this->configFile=$path; }
};
$unload=new class($path) extends PluginUnloadCommand {
    public function __construct(string $path) { parent::__construct(); $this->configFile=$path; }
};
$io=new ConsoleIo(new ConsoleOutput('php://memory'),new ConsoleOutput('php://memory'));
$report=[];
$report['unknown']=$load->run(['Absent'],$io);
$report['optional']=$load->run(['Absent','--optional'],$io);
$report['load']=$load->run(['Fixture','--only-debug','--only-cli','--no-bootstrap','--no-console','--no-middleware','--no-routes','--no-services','--no-events'],$io);
$config=require $path;
$report['flags']=$config['Fixture'];
$report['optionalFlag']=$config['Absent']['optional'];
$report['reload']=$load->run(['Fixture'],$io);
$config=require $path;
$report['reset']=empty($config['Fixture']);
$report['unload']=$unload->run(['Fixture'],$io);
$report['unloadMissing']=$unload->run(['Fixture'],$io);
$report['removeOptional']=$unload->run(['Absent'],$io);
$report['empty']=empty(require $path);
echo json_encode($report,JSON_THROW_ON_ERROR);
