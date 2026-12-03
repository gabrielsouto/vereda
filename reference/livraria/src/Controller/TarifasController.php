<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Datasource\Exception\RecordNotFoundException;
use Cake\Http\Response;
use Cake\Log\Log;
use JsonException;
use stdClass;
use Throwable;

final class TarifasController extends EdicaoController
{
    public function registro(string $editora, string $data): Response
    {
        $editar = $this->request->is('put');
        if ($editar && (!$this->escrita() || !$this->mesmaOrigem())) {
            return $this->falha(403, 'Acesso negado');
        }
        if (!preg_match('/^\+?[0-9]+\z/', $editora) || !$this->idValido((int)$editora) || !$this->dataValida($data)) {
            return $this->falha(404, 'Recurso não encontrado');
        }
        $tabela = $this->fetchTable('Tarifas');
        try {
            $tarifa = $tabela->get([(int)$editora, $data]);
            if ($editar) {
                $in = $this->entrada();
                $obs = $in->observacao ?? null;
                if ($in === null || !($obs === null || is_string($obs))) {
                    return $this->falha(400, 'JSON inválido');
                }
                if (!$this->observacaoValida($obs)) {
                    return $this->invalida();
                }
                $tarifa->set('observacao', $obs);
                $tabela->saveOrFail($tarifa);
            }

            return $this->json(200, $tabela->registro($tarifa));
        } catch (RecordNotFoundException) {
            return $this->falha(404, 'Recurso não encontrado');
        }
    }

    public function lote(): Response
    {
        if (!$this->escrita() || !$this->mesmaOrigem()) {
            return $this->falha(403, 'Acesso negado');
        }
        $in = $this->entrada();
        if ($in === null || !is_int($in->editora_id ?? 0) || !is_array($in->inserir ?? [])) {
            return $this->falha(400, 'JSON inválido');
        }
        $rows = $in->inserir ?? [];
        if (!$this->idValido($in->editora_id ?? 0) || !$this->dataValida($in->desativar_ate ?? null) ||
            !$this->dataValida($in->excluir_ate ?? null) || count($rows) > 100
        ) {
            return $this->invalida();
        }
        $inserir = [];
        foreach ($rows as $row) {
            $valor = $this->decimal($row->valor ?? null);
            $obs = $row->observacao ?? null;
            if (!$this->dataValida($row->vigente_em ?? null) || $valor === null ||
                !is_bool($row->ativa ?? null) || !$this->observacaoValida($obs)
            ) {
                return $this->invalida();
            }
            $inserir[] = ['vigente_em' => $row->vigente_em, 'valor' => $valor, 'ativa' => $row->ativa, 'observacao' => $obs];
        }
        try {
            $result = $this->fetchTable('Tarifas')->aplicar($in->editora_id, $in->desativar_ate, $in->excluir_ate, $inserir);

            return $this->json(200, $result);
        } catch (Throwable $e) {
            Log::error($e->getMessage());

            return $this->falha(500, 'Erro interno');
        }
    }

    private function entrada(): ?stdClass
    {
        try {
            $body = $this->request->getBody()->read(1048577);
            $input = strlen($body) <= 1048576 ? json_decode($body, false, 512, JSON_THROW_ON_ERROR) : null;

            return $input instanceof stdClass ? $input : null;
        } catch (JsonException) {
            return null;
        }
    }

    private function idValido(int $id): bool
    {
        return $id > 0 && $id <= 2147483647;
    }

    private function dataValida(mixed $raw): bool
    {
        return is_string($raw) && preg_match('/^([0-9]{4})-([0-9]{2})-([0-9]{2})\z/', $raw, $match) &&
            checkdate((int)$match[2], (int)$match[3], (int)$match[1]);
    }

    private function observacaoValida(mixed $raw): bool
    {
        return $raw === null || (is_string($raw) && strlen($raw) <= 500);
    }

    private function decimal(mixed $raw): ?string
    {
        if (!is_string($raw) || !preg_match('/^(-?)0*([0-9]+)(?:\.([0-9]{1,4}))?\z/', $raw, $match)) {
            return null;
        }
        $integer = $match[2];
        if (strlen($integer) > 14) {
            return null;
        }
        $fraction = str_pad($match[3] ?? '', 4, '0');
        $sign = $integer === '0' && $fraction === '0000' ? '' : $match[1];

        return $sign . $integer . '.' . $fraction;
    }

    private function invalida(): Response
    {
        return $this->json(422, ['errors' => ['tarifas' => ['formato' => 'Dados de tarifa inválidos']]]);
    }
}
