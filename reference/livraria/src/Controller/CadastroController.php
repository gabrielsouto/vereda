<?php
declare(strict_types=1);

namespace App\Controller;

use App\Model\Cadastro;
use App\Model\EntradaInvalida;
use Cake\Controller\Controller;
use Cake\Datasource\Exception\RecordNotFoundException;
use Cake\Http\Exception\NotFoundException;
use Cake\Http\Response;
use Cake\ORM\Locator\TableLocator;
use Cake\ORM\Query\SelectQuery;
use JsonException;
use PDOException;
use stdClass;
use Throwable;

final class CadastroController extends Controller
{
    private const PAGING = [
        'count', 'totalCount', 'perPage', 'pageCount', 'currentPage',
        'requestedPage', 'start', 'end', 'hasPrevPage', 'hasNextPage',
    ];

    public function catalogo(): Response
    {
        $recursos = [];
        foreach ($this->cadastro()->recursos as $nome => $spec) {
            $relacoes = [];
            foreach ($spec['relacoes'] as $rel) {
                $relacoes[] = array_intersect_key($rel, array_flip(['nome', 'rotulo', 'destino', 'muitas']));
            }
            $recursos[] = ['nome' => $nome, 'rotulo' => $spec['rotulo'], 'campos' => $spec['campos'], 'relacoes' => $relacoes];
        }

        return $this->json(200, ['recursos' => $recursos, 'escrita' => $this->escrita()]);
    }

    public function recurso(string $nome, ?string $raw = null, ?string $relacao = null): Response
    {
        $cadastro = $this->cadastro();
        $metodo = $this->request->getMethod();
        $leitura = in_array($metodo, ['GET', 'HEAD'], true);
        if (!$leitura && (!$this->escrita() || !$this->mesmaOrigem())) {
            return $this->falha(403, 'Acesso negado');
        }
        $id = $raw === null ? null : (int)$raw;
        if (!isset($cadastro->recursos[$nome]) || ($raw !== null && (!preg_match('/^\+?[0-9]+\z/', $raw) || !Cadastro::id($id)))) {
            return $this->falha(404, 'Recurso não encontrado');
        }
        try {
            if ($leitura) {
                return $this->ler($cadastro, $nome, $id, $relacao);
            }
            if ($metodo === 'DELETE') {
                $tabela = $cadastro->tabela($nome);
                $tabela->deleteOrFail($tabela->get($id));

                return $this->response->withStatus(204);
            }
            $body = $this->request->getBody()->read(1048577);
            if (strlen($body) > 1048576 || !($entrada = json_decode($body, false, 512, JSON_THROW_ON_ERROR)) instanceof stdClass) {
                return $this->falha(400, 'JSON inválido');
            }
            $registro = $cadastro->salvar($nome, $id, $entrada);
            if ($metodo === 'POST') {
                return $this->json(201, $registro)->withHeader('Location', '/api/' . $nome . '/' . $registro['id']);
            }

            return $this->json(200, $registro);
        } catch (EntradaInvalida $e) {
            return $this->json(422, ['errors' => $e->erros]);
        } catch (JsonException) {
            return $this->falha(400, 'JSON inválido');
        } catch (NotFoundException | RecordNotFoundException) {
            return $this->falha(404, 'Recurso não encontrado');
        } catch (Throwable $e) {
            for ($causa = $e; $causa !== null; $causa = $causa->getPrevious()) {
                if ($causa instanceof PDOException && str_starts_with((string)$causa->getCode(), '23')) {
                    return $this->falha(409, 'Conflito com os registros existentes');
                }
            }
            throw $e;
        }
    }

    private function ler(Cadastro $cadastro, string $nome, ?int $id, ?string $relacao): Response
    {
        if ($relacao === null) {
            return $id === null ? $this->pagina($cadastro, $nome, $cadastro->query($nome))
                : $this->json(200, $cadastro->detalhe($nome, $id));
        }
        [$destino, $valor] = $cadastro->relacionados($nome, $id, $relacao);
        if ($valor instanceof SelectQuery) {
            return $this->pagina($cadastro, $destino, $valor);
        }

        return $this->json(200, $valor === null ? null : $cadastro->registro($destino, $valor));
    }

    private function pagina(Cadastro $cadastro, string $nome, SelectQuery $query): Response
    {
        $campos = ['id', ...array_column($cadastro->recursos[$nome]['campos'], 'nome')];
        $rows = $this->paginate($query, ['limit' => 20, 'maxLimit' => 100, 'sortableFields' => $campos]);
        $paging = array_intersect_key($rows->pagingParams(), array_flip(self::PAGING));
        $registros = $rows->map(fn ($row) => $cadastro->registro($nome, $row))->toList();

        return $this->json(200, compact('registros', 'paging'));
    }

    private function cadastro(): Cadastro
    {
        return new Cadastro(new TableLocator());
    }

    private function escrita(): bool
    {
        return getenv('LIVRARIA_ESCRITA') === '1';
    }

    private function mesmaOrigem(): bool
    {
        $site = $this->request->getHeaderLine('Sec-Fetch-Site');
        if ($site !== '') {
            return $site === 'same-origin' || $site === 'none';
        }
        $origin = $this->request->getHeaderLine('Origin');
        $uri = $this->request->getUri();
        return $origin === '' || $origin === $uri->getScheme() . '://' . $uri->getAuthority();
    }

    private function falha(int $status, string $mensagem): Response
    {
        return $this->json($status, ['error' => $mensagem]);
    }

    private function json(int $status, mixed $valor): Response
    {
        return $this->response->withStatus($status)->withType('json')
            ->withStringBody(json_encode($valor, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
    }
}
