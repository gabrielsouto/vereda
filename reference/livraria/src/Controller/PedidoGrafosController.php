<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Datasource\Exception\RecordNotFoundException;
use Cake\Http\Response;
use Cake\Log\Log;
use Throwable;

final class PedidoGrafosController extends EdicaoController
{
    public function view(string $raw): Response
    {
        $id = $this->queryId($raw);
        if ($id === null) {
            return $this->falha(404, 'Recurso não encontrado');
        }
        $query = $this->request->getQueryParams();
        $strategy = $query['estrategia'] ?? 'select';
        $minimo = $this->queryId($query['minimo'] ?? null);
        $notasDe = $this->queryId($query['notas_de'] ?? null);
        if (!in_array($strategy, ['', 'select', 'subquery'], true) ||
            (isset($query['minimo']) && $minimo === null) || (isset($query['notas_de']) && $notasDe === null)
        ) {
            return $this->invalido();
        }
        try {
            return $this->json(200, $this->fetchTable('Pedidos')->lerGrafo($id, $strategy ?: 'select', $minimo, $notasDe));
        } catch (RecordNotFoundException) {
            return $this->falha(404, 'Recurso não encontrado');
        }
    }

    public function edit(string $raw): Response
    {
        if (!$this->escrita() || !$this->mesmaOrigem()) {
            return $this->falha(403, 'Acesso negado');
        }
        $id = $this->queryId($raw);
        if ($id === null) {
            return $this->falha(404, 'Recurso não encontrado');
        }
        $in = $this->entrada();
        if ($in === null) {
            return $this->falha(400, 'JSON inválido');
        }
        if (property_exists($in, 'funcionario_id') && !$this->idValido($in->funcionario_id)) {
            return $this->invalido();
        }
        $itens = null;
        if (property_exists($in, 'itens')) {
            if (!is_array($in->itens) || count($in->itens) > 100) {
                return $this->invalido();
            }
            $itens = [];
            $seen = [];
            foreach ($in->itens as $item) {
                $livro = $item->livro_id ?? null;
                $quantidade = $item->quantidade ?? null;
                if (!$this->idValido($livro) || !$this->idValido($quantidade) || isset($seen[$livro])) {
                    return $this->invalido();
                }
                $seen[$livro] = true;
                $data = ['livro_id' => $livro, 'quantidade' => $quantidade];
                if (property_exists($item, 'notas')) {
                    if (!is_array($item->notas) || count($item->notas) > 100) {
                        return $this->invalido();
                    }
                    $data['notas'] = [];
                    foreach ($item->notas as $nota) {
                        $funcionario = $nota->funcionario_id ?? null;
                        $texto = $nota->texto ?? null;
                        if (!$this->idValido($funcionario) || !is_string($texto) || trim($texto) === '' || strlen($texto) > 250) {
                            return $this->invalido();
                        }
                        $data['notas'][] = ['funcionario_id' => $funcionario, 'texto' => $texto];
                    }
                }
                $itens[] = $data;
            }
        }
        try {
            return $this->json(200, $this->fetchTable('Pedidos')->editarGrafo($id, $in->funcionario_id ?? null, $itens));
        } catch (RecordNotFoundException) {
            return $this->falha(404, 'Recurso não encontrado');
        } catch (Throwable $err) {
            Log::error($err->getMessage());

            return $this->falha(500, 'Erro interno');
        }
    }

    private function queryId(mixed $value): ?int
    {
        return is_string($value) && preg_match('/^\+?[0-9]+\z/', $value) && $this->idValido((int)$value) ? (int)$value : null;
    }

    private function idValido(mixed $value): bool
    {
        return is_int($value) && $value > 0 && $value <= 2147483647;
    }

    private function invalido(): Response
    {
        return $this->json(422, ['errors' => ['pedido' => ['formato' => 'Dados do grafo inválidos']]]);
    }
}
