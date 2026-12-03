<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\Datasource\EntityInterface;
use Cake\ORM\Table;

final class TarifasTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('tarifa_editora');
        $this->setPrimaryKey(['editora_id', 'vigente_em']);
    }

    public function registro(EntityInterface $row): array
    {
        $valor = $row->get('valor');
        // PDO_SQLSRV pode omitir o zero antes do ponto.
        $valor = preg_replace('/^(-?)\./', '${1}0.', $valor);

        return [
            'editora_id' => (int)$row->get('editora_id'),
            'vigente_em' => $row->get('vigente_em')->format('Y-m-d'),
            'valor' => $valor,
            'ativa' => $row->get('ativa'),
            'observacao' => $row->get('observacao'),
        ];
    }

    public function aplicar(int $editora, string $desativarAte, string $excluirAte, array $inserir): array
    {
        return $this->getConnection()->transactional(function () use ($editora, $desativarAte, $excluirAte, $inserir): array {
            $atualizadas = $this->updateAll(['ativa' => false], [
                'editora_id' => $editora, 'vigente_em <=' => $desativarAte, 'ativa' => true,
            ]);
            $excluidas = $this->deleteAll([
                'editora_id' => $editora, 'vigente_em <=' => $excluirAte, 'ativa' => false,
            ]);
            $inseridas = 0;
            if ($inserir) {
                $query = $this->insertQuery()->insert(['editora_id', 'vigente_em', 'valor', 'ativa', 'observacao']);
                foreach ($inserir as $row) {
                    $query->values(['editora_id' => $editora] + $row);
                }
                $inseridas = $query->execute()->rowCount();
            }

            return compact('atualizadas', 'excluidas', 'inseridas');
        });
    }
}
