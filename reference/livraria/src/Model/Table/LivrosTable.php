<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

final class LivrosTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('livro');
        $this->belongsTo('Editoras', [
            'foreignKey' => 'editora_id',
            'joinType' => 'INNER',
            'propertyName' => 'editora',
        ]);
        $this->belongsToMany('Autores', [
            'through' => 'AutorLivro',
            'foreignKey' => 'livro_id',
            'targetForeignKey' => 'autor_id',
            'sort' => ['Autores.id' => 'ASC'],
            'dependent' => false,
        ]);
        $this->hasMany('Vinculos', ['className' => 'AutorLivro', 'foreignKey' => 'livro_id']);
        $this->hasMany('Itens', ['foreignKey' => 'livro_id']);
    }
}
