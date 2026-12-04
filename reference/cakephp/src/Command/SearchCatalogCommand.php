<?php
declare(strict_types=1);

namespace App\Command;

use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;
use Cake\Http\Client;
use RuntimeException;
use Throwable;

final class SearchCatalogCommand extends Command
{
    public static function defaultName(): string
    {
        return 'search catalog';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->addArgument('action', [
            'required' => true, 'choices' => ['rebuild', 'put', 'delete', 'find'],
        ])->addOptions([
            'index' => [], 'id' => [], 'title' => [], 'user' => [], 'query' => [],
            'sort' => ['default' => 'asc', 'choices' => ['asc', 'desc']],
            'page' => ['default' => '1'], 'limit' => ['default' => '20'],
        ]);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        try {
            $endpoint = rtrim((string)getenv('CMS_ELASTICSEARCH_URL'), '/');
            $parts = parse_url($endpoint);
            if (!isset($parts['host']) || !in_array($parts['scheme'] ?? '', ['http', 'https'], true) ||
                isset($parts['user']) || isset($parts['query']) || isset($parts['fragment'])) {
                throw new RuntimeException('Endpoint Elasticsearch inválido');
            }
            $alias = $this->indexName((string)getenv('CMS_ELASTICSEARCH_ALIAS'));
            $http = new Client(['timeout' => 5, 'redirect' => false]);
            $send = static function (string $method, string $path, ?array $data = null) use ($http, $endpoint): array {
                $response = $http->{$method}($endpoint . $path, $data === null ? [] :
                    json_encode($data, JSON_THROW_ON_ERROR), ['type' => 'json']);
                if (!$response->isOk()) {
                    throw new RuntimeException('Elasticsearch respondeu HTTP ' . $response->getStatusCode());
                }

                return $response->getJson();
            };
            switch ($args->getArgument('action')) {
                case 'rebuild':
                    $this->rebuild($send, $alias, $this->indexName((string)$args->getOption('index')));
                    break;
                case 'put':
                    $id = $this->positive($args->getOption('id'));
                    $user = $this->positive($args->getOption('user'));
                    $title = (string)$args->getOption('title');
                    if ($title === '') {
                        throw new RuntimeException('Informe --title');
                    }
                    $send('put', "/$alias/_doc/$id?refresh=wait_for&require_alias=true", [
                        'id' => $id, 'title' => $title, 'user_id' => $user,
                    ]);
                    break;
                case 'delete':
                    $id = $this->positive($args->getOption('id'));
                    $send('delete', "/$alias/_doc/$id?refresh=wait_for");
                    break;
                default:
                    $io->out(json_encode($this->find($send, $alias, $args), JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
            }

            return self::CODE_SUCCESS;
        } catch (Throwable $e) {
            $io->err($e->getMessage());

            return self::CODE_ERROR;
        }
    }

    private function indexName(string $name): string
    {
        if (!preg_match('/^[a-z0-9][a-z0-9_.-]{0,126}$/D', $name)) {
            throw new RuntimeException('Nome de índice inválido');
        }

        return $name;
    }

    private function positive(?string $raw): int
    {
        $n = filter_var($raw, FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]);
        if ($n === false || (string)$n !== $raw) {
            throw new RuntimeException('Esperava inteiro positivo');
        }

        return $n;
    }

    private function rebuild(callable $send, string $alias, string $index): void
    {
        if ($alias === $index) {
            throw new RuntimeException('Nome físico deve diferir do alias');
        }
        $rows = $this->fetchTable('Articles')->find()->orderByAsc('Articles.id')->all()->toList();
        $created = $send('put', "/$index", ['mappings' => ['dynamic' => 'strict', 'properties' => [
            'id' => ['type' => 'long'], 'title' => ['type' => 'text'], 'user_id' => ['type' => 'long'],
        ]]]);
        if (!$created['acknowledged']) {
            throw new RuntimeException('Criação do índice sem confirmação');
        }
        foreach ($rows as $article) {
            $send('put', "/$index/_doc/{$article->id}", [
                'id' => (int)$article->id, 'title' => $article->title, 'user_id' => (int)$article->user_id,
            ]);
        }
        $send('post', "/$index/_refresh");
        $changed = $send('post', '/_aliases', ['actions' => [
            ['remove' => ['index' => '*', 'alias' => $alias, 'must_exist' => false]],
            ['add' => ['index' => $index, 'alias' => $alias, 'is_write_index' => true]],
        ]]);
        $actions = $changed['action_results'] ?? [];
        $firstPublication = count($actions) === 2 && $actions[0]['action']['type'] === 'remove'
            && $actions[0]['status'] === 404 && $actions[0]['error']['type'] === 'aliases_not_found_exception'
            && $actions[1]['action']['type'] === 'add' && $actions[1]['status'] === 200;
        if (!$changed['acknowledged'] || ($changed['errors'] && !$firstPublication)) {
            throw new RuntimeException('Troca do alias sem confirmação');
        }
    }

    private function find(callable $send, string $alias, Arguments $args): array
    {
        $page = $this->positive($args->getOption('page'));
        $limit = $this->positive($args->getOption('limit'));
        if ($limit > 100 || $page > intdiv(10000, $limit)) {
            throw new RuntimeException('Paginação inválida');
        }
        $bool = [];
        $q = (string)$args->getOption('query');
        if ($q !== '') {
            $bool['must'] = ['match' => ['title' => $q]];
        }
        if ($args->getOption('user') !== null) {
            $bool['filter'] = ['term' => ['user_id' => $this->positive($args->getOption('user'))]];
        }
        $response = $send('post', "/$alias/_search?allow_partial_search_results=false", [
            'from' => ($page - 1) * $limit, 'size' => $limit, 'track_total_hits' => true,
            'query' => ['bool' => (object)$bool], 'sort' => [['id' => $args->getOption('sort')]],
        ]);
        if ($response['timed_out'] || $response['_shards']['failed'] || $response['hits']['total']['relation'] !== 'eq') {
            throw new RuntimeException('Resultado incompleto do Elasticsearch');
        }

        return ['total' => $response['hits']['total']['value'], 'documents' => array_column($response['hits']['hits'], '_source')];
    }
}
