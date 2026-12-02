<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

final class HabilitacoesTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('habilitacao');
        $this->setEntityClass(\App\Model\Entity\Habilitacao::class);
        $this->belongsTo('Funcionarios', ['foreignKey' => 'funcionario_id']);
    }
}
