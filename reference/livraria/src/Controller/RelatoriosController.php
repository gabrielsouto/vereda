<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Controller\Controller;
use Cake\View\JsonView;

final class RelatoriosController extends Controller
{
    public function livrosPorEditora(): void
    {
        $params = $this->request->getQueryParams();
        $ano = $params['ano'] ?? null;
        $builder = $this->viewBuilder()->setClassName(JsonView::class);
        if ($ano !== null && (!is_string($ano) || !preg_match('/^[0-9]{4}\z/', $ano) || $ano === '0000')) {
            $this->setResponse($this->getResponse()->withStatus(422));
            $this->set('resposta', ['errors' => ['ano' => ['formato' => 'Informe um ano de quatro dígitos']]]);
            $builder->setOption('serialize', 'resposta');

            return;
        }
        $this->set('editoras', $this->fetchTable('Editoras')->livrosPorEditora($ano));
        $builder->setOption('serialize', ['editoras']);
    }
}
