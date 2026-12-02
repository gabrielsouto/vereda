<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

final class AutoresTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('autor');
        $this->setEntityClass(\App\Model\Entity\Autor::class);
        $this->belongsToMany('Livros', [
            'through' => 'AutorLivro',
            'foreignKey' => 'autor_id',
            'targetForeignKey' => 'livro_id',
            'dependent' => false,
        ]);
        $this->hasMany('Vinculos', ['className' => 'AutorLivro', 'foreignKey' => 'autor_id']);
    }
}
