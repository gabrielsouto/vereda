<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Event\EventInterface;
use Cake\Http\Response;

class UsersController extends AppController
{
    public function initialize(): void
    {
        parent::initialize();
        $this->loadComponent('FormProtection');
    }

    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['login']);
    }

    /**
     * O login() do tutorial: com e-mail e senha válidos, volta para ?redirect=
     * ou para a lista de artigos; sem eles, mostra o formulário com o Flash.
     */
    public function login(): ?Response
    {
        $this->request->allowMethod(['get', 'post']);
        $result = $this->Authentication->getResult();
        if ($result && $result->isValid()) {
            return $this->redirect($this->Authentication->getLoginRedirect() ?? '/articles');
        }
        if ($this->request->is('post')) {
            $this->Flash->error('E-mail ou senha inválidos.');
        }

        return null;
    }

    public function logout(): ?Response
    {
        $this->Authentication->logout();
        $this->request->getSession()->destroy();

        return $this->redirect(['controller' => 'Users', 'action' => 'login']);
    }
}
