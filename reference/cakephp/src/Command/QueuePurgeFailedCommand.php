<?php
declare(strict_types=1);

namespace App\Command;

use App\Queue\DatabaseQueue;
use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;

final class QueuePurgeFailedCommand extends Command
{
    public static function defaultName(): string
    {
        return 'queue purge_failed';
    }

    public static function getDescription(): string
    {
        return 'Remove os jobs falhados.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addOption('queue', ['help' => 'Fila (vazio para todas)', 'default' => '']);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $io->out('purged ' . (new DatabaseQueue())->purgeFailed((string)$args->getOption('queue')));

        return static::CODE_SUCCESS;
    }
}
