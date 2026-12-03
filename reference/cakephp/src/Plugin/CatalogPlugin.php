<?php
declare(strict_types=1);

namespace App\Plugin;

use App\Service\CatalogPluginService;
use Cake\Core\BasePlugin;
use Cake\Core\Configure;
use Cake\Core\ContainerInterface;
use Cake\Core\PluginApplicationInterface;
use Cake\Event\Event;
use Cake\Event\EventManagerInterface;
use Cake\Routing\RouteBuilder;
use InvalidArgumentException;
use LogicException;

final class CatalogPlugin extends BasePlugin
{
    private bool $booted = false;
    private ?CatalogPluginService $catalog = null;
    private EventManagerInterface $catalogEvents;

    public function bootstrap(PluginApplicationInterface $app): void
    {
        if ($this->booted) {
            throw new LogicException('Inicialização do catálogo já solicitada');
        }
        $this->booted = true;
        Configure::load('catalog_plugin');
        Configure::load('catalog_cms');
        $label = getenv('VEREDA_CATALOG_LABEL');
        if ($label !== false) {
            Configure::write('VeredaCatalog.label', $label);
        }
        $attempts = getenv('VEREDA_CATALOG_ATTEMPTS');
        if ($attempts !== false) {
            if (!preg_match('/^\+?[0-9]+$/D', $attempts) || (int)$attempts < 1 || (int)$attempts > 10) {
                throw new InvalidArgumentException('VEREDA_CATALOG_ATTEMPTS deve ser um inteiro entre 1 e 10');
            }
            Configure::write('VeredaCatalog.attempts', (int)$attempts);
        }
        parent::bootstrap($app);
    }

    public function services(ContainerInterface $container): void
    {
        $this->catalog = new CatalogPluginService(
            Configure::read('VeredaCatalog.label'),
            Configure::read('VeredaCatalog.attempts'),
        );
        $container->addShared(CatalogPluginService::class, $this->catalog);
    }

    public function events(EventManagerInterface $eventManager): EventManagerInterface
    {
        $this->catalogEvents = $eventManager;
        $eventManager->on('Application.buildContainer', function (): void {
            $this->catalog->bootstrap();
        });
        $eventManager->on('Catalog.ready', function (): void {
            $this->catalog->phases[] = 'ready';
        });

        return $eventManager;
    }

    public function routes(RouteBuilder $routes): void
    {
        $routes->connect('/plugin-catalog', 'CatalogPlugin::index', ['_name' => 'catalog:plugin'])
            ->setMethods(['GET', 'HEAD']);
        if ($this->catalog === null) {
            // No console, o CommandRunner carrega as rotas antes de montar o
            // contêiner. As fases do catálogo só existem na aplicação HTTP.
            return;
        }
        $this->catalog->phases[] = 'routes';
        $this->catalogEvents->dispatch(new Event('Catalog.ready', $this));
    }
}
