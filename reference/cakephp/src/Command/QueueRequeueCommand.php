<?php
declare(strict_types=1);

namespace App\Command;

use App\Queue\DatabaseQueue;
use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;

/**
 * Devolve um job falhado à fila, como "bin/cake queue requeue" do
 * cakephp/queue, que reenvia os registros de queue_failed_jobs.
 */
final class QueueRequeueCommand extends Command
{
    public static function defaultName(): string
    {
        return 'queue requeue';
    }

    public static function getDescription(): string
    {
        return 'Devolve um job falhado à fila, com as tentativas zeradas.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addArgument('id', ['help' => 'Identificador do job', 'required' => true]);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $queue = new DatabaseQueue();
        $id = (int)$args->getArgument('id');
        if ($id <= 0 || $queue->get($id) === null) {
            $io->err("o job {$args->getArgument('id')} não existe");

            return static::CODE_ERROR;
        }
        if (!$queue->requeue($id)) {
            $io->err("o job {$id} não está falhado");

            return static::CODE_ERROR;
        }
        $io->out("requeued {$id}");

        return static::CODE_SUCCESS;
    }
}
