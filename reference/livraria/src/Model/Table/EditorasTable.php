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

    public function precosPorEditora(?array $ids, string $titulo, string $padrao, ?int $teto): array
    {
        $query = $this->find();
        $func = $query->func();
        $preco = $func->cast('Livros.preco', 'DECIMAL(18,2)');
        $media = $func->avg($preco);
        $query->select([
            'Editoras.id', 'total' => $func->sum($preco), 'media' => $media,
            'menor' => $func->min($preco), 'maior' => $func->max($preco),
        ])->leftJoinWith('Livros', static function (SelectQuery $livros) use ($titulo, $padrao): SelectQuery {
            $filtro = $livros->expr()->or([]);
            if ($titulo !== '') {
                $filtro->eq('Livros.titulo', $titulo, 'string');
            }
            if ($padrao !== '') {
                $filtro->like('Livros.titulo', $padrao, 'string');
            }

            return $filtro->count() ? $livros->where($filtro) : $livros;
        })->groupBy('Editoras.id')->orderByAsc('Editoras.id');
        if ($ids !== null) {
            $query->where($ids ? $query->expr()->in('Editoras.id', $ids, 'integer') : $query->expr('1 = 0'));
        }
        if ($teto !== null) {
            $query->having($query->expr()->or([])->isNull(clone $media)
                ->not($query->expr()->gt(clone $media, $teto, 'integer')));
        }

        $result = [];
        foreach ($query as $editora) {
            $result[] = [
                'id' => (int)$editora->id,
                'total' => $editora->total === null ? null : round((float)$editora->total, 2),
                'media' => $editora->media === null ? null : round((float)$editora->media, 2),
                'menor' => $editora->menor === null ? null : (float)$editora->menor,
                'maior' => $editora->maior === null ? null : (float)$editora->maior,
            ];
        }

        return $result;
    }
}
