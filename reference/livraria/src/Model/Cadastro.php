<?php
declare(strict_types=1);

namespace App\Model;

use Cake\Datasource\EntityInterface;
use Cake\Database\Expression\IdentifierExpression;
use Cake\Datasource\Exception\RecordNotFoundException;
use Cake\ORM\Locator\TableLocator;
use Cake\ORM\Query\SelectQuery;
use Cake\ORM\Table;
use DateTimeImmutable;
use DateTimeInterface;
use stdClass;

/** Manutenção de entidades da livraria sobre as Tables do CakePHP. */
final class Cadastro
{
    private const DATA = 'Y-m-d\TH:i:s';

    public readonly array $recursos;

    public function __construct(private readonly TableLocator $locator)
    {
        $this->recursos = Catalogo::recursos();
    }

    public static function id(mixed $valor): bool
    {
        return is_int($valor) && $valor > 0 && $valor <= 2147483647;
    }

    public function tabela(string $nome): Table
    {
        return $this->locator->get($this->recursos[$nome]['tabela']);
    }

    public function query(string $nome): SelectQuery
    {
        $table = $this->tabela($nome);

        return $table->find()->orderBy([$table->aliasField('id') => 'ASC']);
    }

    public function registro(string $nome, EntityInterface $entity): array
    {
        $registro = ['id' => (int)$entity->get('id')];
        foreach ($this->recursos[$nome]['campos'] as $campo) {
            $value = $entity->get($campo['nome']);
            $registro[$campo['nome']] = match ($campo['tipo']) {
                'id', 'inteiro' => $value === null ? null : (int)$value,
                'data' => $value instanceof DateTimeInterface ? $value->format(self::DATA) : str_replace(' ', 'T', substr($value, 0, 19)),
                default => rtrim((string)$value, ' '),
            };
        }

        return $registro;
    }

    public function detalhe(string $nome, int $id): array
    {
        $registro = $this->registro($nome, $this->tabela($nome)->get($id));
        if ($nome === 'livros') {
            $registro['autor_ids'] = $this->query('autorias')->where(['livro_id' => $id])
                ->all()->map(static fn ($row) => (int)$row->autor_id)->toList();
        } elseif ($nome === 'pedidos') {
            $registro['itens'] = $this->query('itens')->where(['pedido_id' => $id])
                ->all()->map(fn ($row) => $this->registro('itens', $row))->toList();
        }

        return $registro;
    }

    /** Da origem obtém o registro direto ou a consulta da coleção inversa. */
    public function relacionados(string $origem, int $id, string $relacao): array
    {
        foreach ($this->recursos[$origem]['relacoes'] as $rel) {
            if ($rel['nome'] !== $relacao) {
                continue;
            }
            $fonte = $this->tabela($origem)->get($id);
            $destino = $rel['destino'];
            if (!empty($rel['direta'])) {
                $chave = $fonte->get($rel['chave']);

                return [$destino, $chave === null ? null : $this->tabela($destino)->get($chave)];
            }
            $query = $this->query($destino);
            if (isset($rel['juncao'])) {
                $juncao = $this->locator->get($rel['juncao']);
                $sub = $juncao->find()->select([$rel['alvo']])->where([$rel['chave'] => $id]);
                $query->where([$this->tabela($destino)->aliasField('id') . ' IN' => $sub]);
            } else {
                $query->where([$rel['chave'] => $id]);
            }

            return [$destino, $rel['muitas'] ? $query : $query->first()];
        }
        throw new RecordNotFoundException('Relação inexistente');
    }

    public function salvar(string $nome, ?int $id, stdClass $entrada): array
    {
        $tabela = $this->tabela($nome);

        return $tabela->getConnection()->transactional(function () use ($nome, $id, $entrada, $tabela): array {
            if ($id !== null && ($nome === 'livros' || $nome === 'pedidos')) {
                // Bloqueia a origem da coleção antes de ler os vínculos atuais.
                $campo = $this->recursos[$nome]['campos'][0]['nome'];
                $tabela->updateQuery()->set([$campo => new IdentifierExpression($campo)])
                    ->where(['id' => $id])->execute();
            }
            $entity = $id === null ? $tabela->newEmptyEntity() : $tabela->get($id);
            $colunas = $this->colunas($nome, $entrada);
            $entity->set($colunas, ['guard' => false]);
            $tabela->saveOrFail($entity, ['atomic' => false]);
            $salvo = (int)$entity->id;
            if ($nome === 'livros' && property_exists($entrada, 'autor_ids')) {
                $this->salvarAutores($salvo, $entrada->autor_ids);
            }
            if ($nome === 'pedidos' && property_exists($entrada, 'itens')) {
                $this->salvarItens($salvo, $entrada->itens);
            }

            return $this->detalhe($nome, $salvo);
        });
    }

    private function colunas(string $nome, stdClass $entrada): array
    {
        $erros = $colunas = [];
        foreach ($this->recursos[$nome]['campos'] as $campo) {
            $chave = $campo['nome'];
            $valor = $entrada->$chave ?? null;
            $mensagem = $this->validar($campo, $valor);
            if ($mensagem === null && is_string($valor)) {
                $valor = trim($valor);
            }
            if ($mensagem === null && $valor !== null && isset($campo['destino'])
                && !$this->tabela($campo['destino'])->exists(['id' => $valor])) {
                $mensagem = 'A referência não existe';
            }
            if ($mensagem !== null) {
                $erros[$chave] = ['invalido' => $mensagem];
            }
            $colunas[$chave] = $valor;
        }
        if ($erros !== []) {
            throw new EntradaInvalida($erros);
        }

        return $colunas;
    }

    private function validar(array $campo, mixed $valor): ?string
    {
        if ($valor === null) {
            return empty($campo['opcional']) ? 'Campo obrigatório' : null;
        }
        if ($campo['tipo'] === 'id' || $campo['tipo'] === 'inteiro') {
            return self::id($valor) ? null : 'Informe um inteiro positivo';
        }
        if (!is_string($valor)) {
            return 'Informe um texto';
        }
        $valor = trim($valor);

        return match ($campo['tipo']) {
            'texto' => $valor === '' || mb_strlen($valor) > $campo['limite'] ? 'Texto vazio ou acima do limite' : null,
            'digitos' => strlen($valor) !== $campo['limite'] || !ctype_digit($valor) ? 'Informe a quantidade de dígitos exigida' : null,
            'decimal' => preg_match('/^(0|[1-9][0-9]{0,15})\.[0-9]{2}\z/', $valor)
                ? null : 'Informe um valor com duas casas decimais',
            'data' => $this->dataValida($valor) ? null : 'Informe data e hora no formato AAAA-MM-DDTHH:MM:SS',
        };
    }

    private function dataValida(string $valor): bool
    {
        $data = DateTimeImmutable::createFromFormat(self::DATA, $valor);

        return $data !== false && $data->format(self::DATA) === $valor && (int)$data->format('Y') >= 1753;
    }

    private function salvarAutores(int $livro, mixed $ids): void
    {
        if (!is_array($ids)) {
            throw EntradaInvalida::campo('autor_ids', 'Informe uma lista de autores');
        }
        $table = $this->tabela('autorias');
        $existentes = [];
        foreach ($this->query('autorias')->where(['livro_id' => $livro])->all() as $atual) {
            $autor = (int)$atual->autor_id;
            if (in_array($autor, $ids, true)) {
                $existentes[$autor] = true;
            } else {
                $table->deleteOrFail($atual, ['atomic' => false]);
            }
        }
        $visitados = [];
        foreach ($ids as $autor) {
            if (!self::id($autor) || isset($visitados[$autor])) {
                throw EntradaInvalida::campo('autor_ids', 'Informe autores distintos com IDs válidos');
            }
            $visitados[$autor] = true;
            if (isset($existentes[$autor])) {
                continue;
            }
            if (!$this->tabela('autores')->exists(['id' => $autor])) {
                throw EntradaInvalida::campo('autor_ids', 'A referência não existe');
            }
            $entity = $table->newEmptyEntity()->set(['autor_id' => $autor, 'livro_id' => $livro]);
            $table->saveOrFail($entity, ['atomic' => false]);
        }
    }

    private function salvarItens(int $pedido, mixed $itens): void
    {
        if (!is_array($itens)) {
            throw EntradaInvalida::campo('itens', 'Informe uma lista de itens');
        }
        $table = $this->tabela('itens');
        $existentes = [];
        foreach ($this->query('itens')->where(['pedido_id' => $pedido])->all() as $atual) {
            $existentes[(int)$atual->livro_id] = $atual;
        }
        $visitados = [];
        foreach ($itens as $item) {
            $livro = $item->livro_id ?? null;
            $quantidade = $item->quantidade ?? null;
            if (!self::id($livro) || !self::id($quantidade) || isset($visitados[$livro])) {
                throw EntradaInvalida::campo('itens', 'Informe livros distintos e quantidades positivas');
            }
            $visitados[$livro] = true;
            $entity = $existentes[$livro] ?? null;
            if ($entity === null) {
                if (!$this->tabela('livros')->exists(['id' => $livro])) {
                    throw EntradaInvalida::campo('itens', 'A referência não existe');
                }
                $entity = $table->newEmptyEntity()->set(['pedido_id' => $pedido, 'livro_id' => $livro]);
            }
            $entity->set('quantidade', $quantidade);
            $table->saveOrFail($entity, ['atomic' => false]);
        }
        foreach ($existentes as $livro => $entity) {
            if (!isset($visitados[$livro])) {
                $table->deleteOrFail($entity, ['atomic' => false]);
            }
        }
    }
}
