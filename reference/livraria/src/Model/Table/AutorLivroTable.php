<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Table;

final class AutorLivroTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('autor_livro');
        $this->belongsTo('Autores', ['foreignKey' => 'autor_id']);
        $this->belongsTo('Livros', ['foreignKey' => 'livro_id']);
    }
}
