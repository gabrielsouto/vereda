<?php
declare(strict_types=1);

namespace App\Model\Table;

use Cake\ORM\Query\SelectQuery;
use Cake\ORM\Table;

final class EditorasTable extends Table
{
    public function initialize(array $config): void
    {
        $this->setTable('editora');
        $this->hasMany('Livros', ['foreignKey' => 'editora_id']);
    }

    public function livrosPorEditora(?string $ano): array
    {
        $query = $this->find();
        $query->select(['Editoras.id', 'Editoras.nome', 'total_livros' => $query->func()->count('Livros.id')])
            ->leftJoinWith('Livros', static function (SelectQuery $livros) use ($ano): SelectQuery {
                return $ano === null ? $livros : $livros->where(['Livros.ano_publicacao' => $ano]);
            })
            ->groupBy(['Editoras.id', 'Editoras.nome'])
            ->orderByAsc('Editoras.id');

        $result = [];
        foreach ($query as $editora) {
            $result[] = [
                'id' => (int)$editora->id,
                'nome' => $editora->nome,
                'total_livros' => (int)$editora->total_livros,
            ];
        }

        return $result;
    }
}
