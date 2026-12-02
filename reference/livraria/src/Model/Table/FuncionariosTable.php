<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

final class FuncionariosTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('funcionario');
        $this->belongsTo('Gerentes', [
            'className' => self::class,
            'foreignKey' => 'gerente_id',
            'joinType' => 'LEFT',
            'propertyName' => 'gerente',
        ]);
        $this->hasOne('Habilitacoes', [
            'foreignKey' => 'funcionario_id',
            'joinType' => 'LEFT',
            'propertyName' => 'habilitacao',
        ]);
        $this->hasMany('Subordinados', ['className' => self::class, 'foreignKey' => 'gerente_id']);
        $this->hasMany('Pedidos', ['foreignKey' => 'funcionario_id']);
    }
}
