<?php
declare(strict_types=1);

/**
 * CakePHP(tm) : Rapid Development Framework (https://cakephp.org)
 * Copyright (c) Cake Software Foundation, Inc. (https://cakefoundation.org)
 *
 * Licensed under The MIT License
 * For full copyright and license information, please see the LICENSE.txt
 * Redistributions of files must retain the above copyright notice.
 *
 * @copyright Copyright (c) Cake Software Foundation, Inc. (https://cakefoundation.org)
 * @link      https://cakephp.org CakePHP(tm) Project
 * @since     3.3.0
 * @license   https://opensource.org/licenses/mit-license.php MIT License
 */
namespace App;

use App\Middleware\CorrelatedErrorMiddleware;
use App\Middleware\HostHeaderMiddleware;
use App\Middleware\RequestDiagnosticsMiddleware;
use App\Lock\Engine\DatabaseLockEngine;
use App\Plugin\CatalogPlugin;
use Authentication\AuthenticationService;
use Authentication\AuthenticationServiceInterface;
use Authentication\AuthenticationServiceProviderInterface;
use Authentication\Middleware\AuthenticationMiddleware;
use Authorization\AuthorizationService;
use Authorization\AuthorizationServiceInterface;
use Authorization\AuthorizationServiceProviderInterface;
use Authorization\Middleware\AuthorizationMiddleware;
use Authorization\Policy\OrmResolver;
use Cake\Core\BasePlugin;
use Cake\Core\Configure;
use Cake\Core\ContainerInterface;
use Cake\Datasource\FactoryLocator;
use Cake\Event\EventManagerInterface;
use Cake\Http\BaseApplication;
use Cake\Http\Middleware\BodyParserMiddleware;
use Cake\Http\Middleware\CsrfProtectionMiddleware;
use Cake\Http\Middleware\SecurityHeadersMiddleware;
use Cake\Http\MiddlewareQueue;
use Cake\Lock\Lock;
use Cake\ORM\Locator\TableLocator;
use Cake\Routing\Middleware\AssetMiddleware;
use Cake\Routing\Middleware\RoutingMiddleware;
use Closure;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Http\Server\RequestHandlerInterface;

/**
 * Application setup class.
 *
 * This defines the bootstrapping logic and middleware layers you
 * want to use in your application.
 *
 * @extends \Cake\Http\BaseApplication<\App\Application>
 */
class Application extends BaseApplication implements
    AuthenticationServiceProviderInterface,
    AuthorizationServiceProviderInterface
{
    /**
     * Load all the application configuration and bootstrap logic.
     *
     * @return void
     */
    public function bootstrap(): void
    {
        // Call parent to load bootstrap from files.
        parent::bootstrap();
        $this->addPlugin(new BasePlugin([
            'name' => 'Caderno',
            'path' => ROOT . DS . 'plugins' . DS . 'Caderno' . DS,
        ]));
        $this->addPlugin(new CatalogPlugin(['name' => 'VeredaCatalog']));
        // Locks na tabela vereda_locks da base, divididos pelo servidor e pelo console.
        if (Lock::getConfig('default') === null) {
            Lock::setConfig('default', ['className' => DatabaseLockEngine::class, 'prefix' => 'cms_', 'ttl' => 300]);
        }

        // By default, does not allow fallback classes.
        FactoryLocator::add(
            'Table',
            (new TableLocator())->allowFallbackClass(false),
        );
    }

    /**
     * Setup the middleware queue your application will use.
     *
     * @param \Cake\Http\MiddlewareQueue $middlewareQueue The middleware queue to setup.
     * @return \Cake\Http\MiddlewareQueue The updated middleware queue.
     */
    public function middleware(MiddlewareQueue $middlewareQueue): MiddlewareQueue
    {
        $security = (new SecurityHeadersMiddleware())->noSniff()
            ->setXFrameOptions(SecurityHeadersMiddleware::DENY)->setReferrerPolicy('same-origin');
        $middlewareQueue
            ->add($security)
            ->add(new RequestDiagnosticsMiddleware())
            // Catch any exceptions in the lower layers,
            // and make an error page/response
            ->add(new CorrelatedErrorMiddleware(Configure::read('Error'), $this))

            // Validate Host header to prevent Host Header Injection attacks.
            // In production, ensures App.fullBaseUrl is configured and validates
            // the incoming Host header against it.
            ->add(new HostHeaderMiddleware())

            // Handle plugin/theme assets like CakePHP normally does.
            ->add(new AssetMiddleware([
                'cacheTime' => Configure::read('Asset.cacheTime'),
            ]))

            // Add routing middleware.
            // If you have a large number of routes connected, turning on routes
            // caching in production could improve performance.
            // See https://github.com/CakeDC/cakephp-cached-routing
            ->add(new RoutingMiddleware($this))

            // Parse various types of encoded request bodies so that they are
            // available as array through $request->getData()
            // https://book.cakephp.org/5/en/controllers/middleware.html#body-parser-middleware
            ->add(new BodyParserMiddleware())

            // Cross Site Request Forgery (CSRF) Protection Middleware
            // https://book.cakephp.org/5/en/security/csrf.html#cross-site-request-forgery-csrf-middleware
            ->add($this->csrf())

            // Capítulos de autenticação e autorização do tutorial de CMS.
            ->add(new AuthenticationMiddleware($this))
            // As actions que não chamam authorize() seguem liberadas; só edit e
            // delete de artigos conferem o autor.
            ->add(new AuthorizationMiddleware($this, ['requireAuthorizationCheck' => false]));

        return $middlewareQueue;
    }

    /**
     * Login por e-mail e senha, com a identidade guardada na sessão. Quem não está
     * logado vai para /users/login?redirect=..., como no tutorial.
     */
    public function getAuthenticationService(ServerRequestInterface $request): AuthenticationServiceInterface
    {
        $fields = ['username' => 'email', 'password' => 'password'];
        if (($request->getAttribute('params', [])['controller'] ?? null) === 'ArticleAccess') {
            $service = new AuthenticationService();
            $peer = $request->getServerParams()['REMOTE_ADDR'] ?? '';
            $secure = $request->getUri()->getScheme() === 'https' || in_array($peer, ['127.0.0.1', '::1'], true);
            if ($request->hasHeader('Authorization') && $secure) {
                // A solicitação explícita de Basic tem precedência sobre o cookie.
                $service->loadAuthenticator('Authentication.HttpBasic', ['fields' => $fields, 'skipChallenge' => true]);
            } else {
                $service->loadAuthenticator('Authentication.Session');
            }

            return $service;
        }
        $service = new AuthenticationService([
            'unauthenticatedRedirect' => '/users/login',
            'queryParam' => 'redirect',
        ]);
        $service->loadAuthenticator('Authentication.Session');
        $service->loadAuthenticator('Authentication.Form', [
            'fields' => $fields,
            'loginUrl' => '/users/login',
        ]);

        return $service;
    }

    public function getAuthorizationService(ServerRequestInterface $request): AuthorizationServiceInterface
    {
        return new AuthorizationService(new OrmResolver());
    }

    /**
     * A API do CMS recebe JSON. Um navegador só envia application/json para
     * outra origem depois de um preflight CORS, que esta aplicação não autoriza.
     * Formulários HTML continuam exigindo o token CSRF.
     */
    protected function csrf(): Closure
    {
        $csrf = new CsrfProtectionMiddleware([
            'httponly' => true,
        ]);
        $csrf->skipCheckCallback(fn (ServerRequestInterface $request): bool => str_starts_with(
            strtolower($request->getHeaderLine('Content-Type')),
            'application/json',
        ));

        return static function (ServerRequestInterface $request, RequestHandlerInterface $handler) use ($csrf): ResponseInterface {
            $params = $request->getAttribute('params', []);
            if (
                in_array($request->getMethod(), ['GET', 'HEAD', 'OPTIONS'], true)
                && (
                    (($params['controller'] ?? null) === 'Journal' && in_array($params['action'] ?? null, ['display', 'preview'], true))
                    || (($params['controller'] ?? null) === 'HttpPolicies' && ($params['action'] ?? null) === 'status')
                )
            ) {
                // Páginas públicas de leitura não geram cookie de formulário.
                return $handler->handle($request);
            }

            return $csrf->process($request, $handler);
        };
    }

    /**
     * Register application container services.
     *
     * @param \Cake\Core\ContainerInterface $container The Container to update.
     * @return void
     * @link https://book.cakephp.org/5/en/development/dependency-injection.html#dependency-injection
     */
    public function services(ContainerInterface $container): void
    {
        $container->add(\App\Service\CatalogLabels::class);
        // Allow your Tables to be dependency injected
        //$container->delegate(new \Cake\ORM\Locator\TableContainer());
    }

    /**
     * Register custom event listeners here
     *
     * @param \Cake\Event\EventManagerInterface $eventManager
     * @return \Cake\Event\EventManagerInterface
     * @link https://book.cakephp.org/5/en/core-libraries/events.html#registering-listeners
     */
    public function events(EventManagerInterface $eventManager): EventManagerInterface
    {
        // $eventManager->on(new SomeCustomListenerClass());

        return $eventManager;
    }
}
