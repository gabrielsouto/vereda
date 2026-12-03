<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Controller\Controller;
use Cake\View\JsonView;

final class RelatoriosController extends Controller
{
    public function precosPorEditora(): void
    {
        $params = $this->request->getQueryParams();
        foreach (['editoras', 'titulo', 'padrao', 'teto'] as $campo) {
            if (isset($params[$campo]) && !is_string($params[$campo])) {
                $this->filtroPrecosInvalido();

                return;
            }
        }
        $inteiro = '/^[0-9]{1,9}\z/';
        $ids = null;
        if (isset($params['editoras'])) {
            $ids = $params['editoras'] === '' ? [] : explode(',', $params['editoras']);
            if (count($ids) > 100 || array_filter($ids, static fn ($id) => !preg_match($inteiro, $id) || (int)$id <= 0)) {
                $this->filtroPrecosInvalido();

                return;
            }
            $ids = array_map('intval', $ids);
        }
        $teto = $params['teto'] ?? null;
        if ($teto !== null && !preg_match($inteiro, $teto)) {
            $this->filtroPrecosInvalido();

            return;
        }
        $this->set('editoras', $this->fetchTable('Editoras')->precosPorEditora(
            $ids,
            $params['titulo'] ?? '',
            $params['padrao'] ?? '',
            $teto === null ? null : (int)$teto,
        ));
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', ['editoras']);
    }

    private function filtroPrecosInvalido(): void
    {
        $this->setResponse($this->getResponse()->withStatus(422));
        $this->set('resposta', ['errors' => ['filtros' => ['formato' => 'Filtros de preço inválidos']]]);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'resposta');
    }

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
