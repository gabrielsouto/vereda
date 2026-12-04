<?php
declare(strict_types=1);

namespace App\Command;

use App\Queue\DatabaseQueue;
use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;

final class QueueStatusCommand extends Command
{
    public static function defaultName(): string
    {
        return 'queue status';
    }

    public static function getDescription(): string
    {
        return 'Mostra a situação e as tentativas de um job.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addArgument('id', ['help' => 'Identificador do job', 'required' => true]);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $id = (int)$args->getArgument('id');
        $job = $id > 0 ? (new DatabaseQueue())->get($id) : null;
        if ($job === null) {
            $io->err("o job {$args->getArgument('id')} não existe");

            return static::CODE_ERROR;
        }
        $io->out(sprintf('%s attempts=%d/%d', $job['state'], $job['attempts'], $job['max_attempts']));

        return static::CODE_SUCCESS;
    }
}
