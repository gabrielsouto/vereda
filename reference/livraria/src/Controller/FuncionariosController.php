<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Controller\Controller;
use Cake\View\JsonView;

final class FuncionariosController extends Controller
{
    public function index(): void
    {
        $funcionarios = $this->fetchTable('Funcionarios')->find()
            ->select([
                'Funcionarios.id', 'Funcionarios.nome', 'Funcionarios.gerente_id',
                'Gerentes.id', 'Gerentes.nome',
                'Habilitacoes.id', 'Habilitacoes.numero', 'Habilitacoes.categoria',
            ])
            ->contain(['Gerentes', 'Habilitacoes'])
            ->orderBy(['Funcionarios.id' => 'ASC'])
            ->all();
        $this->set(compact('funcionarios'));
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'funcionarios');
    }
}
