<?php
declare(strict_types=1);

namespace App\Command;

use Cake\Cache\Cache;
use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;

final class CatalogListCommand extends Command
{
    public const AUTHORS = ['all', 'lia', 'rui'];
    public const FORMATS = ['text', 'json'];

    public static function defaultName(): string
    {
        return 'catalog list';
    }

    public static function getDescription(): string
    {
        return 'Lista artigos do catálogo.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addArgument('author', ['help' => 'Autor do catálogo', 'required' => true, 'choices' => self::AUTHORS])
            ->addOption('format', ['help' => 'Formato da saída', 'default' => 'text', 'choices' => self::FORMATS])
            ->addOption('cached', ['help' => 'Usa o cache catalog e informa hit ou miss', 'boolean' => true]);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $query = $this->fetchTable('Articles')->find()->orderByAsc('Articles.id');
        $author = $args->getArgument('author');
        if ($author !== 'all') {
            $query->find('ownedBy', email: $author . '@example.org');
        }
        $cached = (bool)$args->getOption('cached');
        if ($cached) {
            $key = 'catalog_' . $author;
            $hit = Cache::read($key, 'catalog') !== null;
            $query->cache($key, 'catalog');
        }
        if ($args->getOption('format') === 'json') {
            $items = $query->all()->map(static fn ($row): array => [
                'id' => (int)$row->id, 'title' => $row->title,
            ])->toList();
            $io->out(json_encode($items, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
        } else {
            foreach ($query as $row) {
                $io->out($row->id . "\t" . $row->title);
            }
        }

        if ($cached) {
            $io->err('cache: ' . ($hit ? 'hit' : 'miss'));
        }

        return static::CODE_SUCCESS;
    }
}
