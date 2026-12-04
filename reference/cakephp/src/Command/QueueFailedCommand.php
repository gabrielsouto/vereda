<?php
declare(strict_types=1);

namespace App\Command;

use App\Queue\DatabaseQueue;
use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;

final class QueueFailedCommand extends Command
{
    public static function defaultName(): string
    {
        return 'queue failed';
    }

    public static function getDescription(): string
    {
        return 'Lista os jobs falhados com o último erro.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addOption('queue', ['help' => 'Fila (vazio para todas)', 'default' => '']);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        foreach ((new DatabaseQueue())->failed((string)$args->getOption('queue')) as $job) {
            $io->out(sprintf('%d %s attempts=%d/%d %s', $job['id'], $job['job'], $job['attempts'], $job['max_attempts'], $job['last_error']));
        }

        return static::CODE_SUCCESS;
    }
}
