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
use Cake\Core\PluginCollection;
use Cake\Core\BasePlugin;
use Cake\Core\PluginConfig;
use Cake\Command\PluginListCommand;
use Cake\Command\PluginLoadedCommand;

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
$report['load']=$load->run(['Fixture','--only-debug','--only-cli','--no-bootstrap','--no-console','--no-middleware','--no-routes','--no-services'],$io);
$config=require $path;
$report['flags']=$config['Fixture'];
$report['optionalFlag']=$config['Absent']['optional'];
// The Cake installation is disposable in CI. Restore its config byte for
// byte after the real list command reads the same selection.
$realConfig=CONFIG.'plugins.php';
$original=is_file($realConfig)?file_get_contents($realConfig):null;
try {
    file_put_contents($realConfig,file_get_contents($path));
    PluginConfig::clearCache();
    $collection=new PluginCollection();
    $collection->add(new BasePlugin(['name'=>'Fixture','path'=>$root.'/Fixture/']));
    Plugin::setCollection($collection);
    $capture=function(string $class): string {
        $out=fopen('php://memory','w+');
        $console=new ConsoleIo(new ConsoleOutput($out),new ConsoleOutput('php://stderr'));
        if ((new $class())->run([],$console)!==0) {
            throw new RuntimeException($class.' failed');
        }
        rewind($out);
        return stream_get_contents($out);
    };
    $list=$capture(PluginListCommand::class);
    $report['listed']=[
        preg_match('/\\|\\s*Absent\\s*\\|\\s*\\|/',$list)===1,
        preg_match('/\\|\\s*Fixture\\s*\\|\\s*X\\s*\\|/',$list)===1,
    ];
    $report['loaded']=preg_split('/\\s+/',trim($capture(PluginLoadedCommand::class)));
} finally {
    if($original===null){unlink($realConfig);}else{file_put_contents($realConfig,$original);}
    PluginConfig::clearCache();
}
$report['reload']=$load->run(['Fixture'],$io);
$config=require $path;
$report['reset']=empty($config['Fixture']);
$report['unload']=$unload->run(['Fixture'],$io);
$report['unloadMissing']=$unload->run(['Fixture'],$io);
$report['removeOptional']=$unload->run(['Absent'],$io);
$report['empty']=empty(require $path);
echo json_encode($report,JSON_THROW_ON_ERROR);
