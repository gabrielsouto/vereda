<?php
declare(strict_types=1);

namespace App\Command;

use App\Job\JournalAppendJob;
use App\Queue\DatabaseQueue;
use App\Queue\Worker;
use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;

/**
 * Reserva e executa jobs, como "bin/cake queue worker" do cakephp/queue, com
 * --max-jobs e --max-runtime. Cada desfecho vira uma linha.
 */
final class QueueWorkerCommand extends Command
{
    public static function defaultName(): string
    {
        return 'queue worker';
    }

    public static function getDescription(): string
    {
        return 'Reserva e executa jobs até a fila esvaziar ou até um limite.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addOption('queue', ['help' => 'Fila', 'default' => 'default'])
            ->addOption('name', ['help' => 'Nome do worker nas reservas e no trabalho'])
            ->addOption('max-jobs', ['help' => 'Encerra depois desse número de jobs', 'default' => '0'])
            ->addOption('max-runtime', ['help' => 'Encerra depois desse tempo (segundos)', 'default' => '0'])
            ->addOption('sleep', ['help' => 'Espera entre consultas sem job (milissegundos)', 'default' => '200'])
            ->addOption('retry-delay', ['help' => 'Espera antes de cada nova tentativa (segundos)', 'default' => '0'])
            ->addOption('lease', ['help' => 'Prazo da reserva (segundos)', 'default' => '60']);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $name = (string)($args->getOption('name') ?: 'cake-' . getmypid());
        $worker = new Worker(
            new DatabaseQueue(),
            ['journal.append' => new JournalAppendJob($name)],
            (string)$args->getOption('queue'),
            $name,
            (int)$args->getOption('lease') * 1000,
            (int)$args->getOption('retry-delay') * 1000,
        );
        $worker->run(
            (int)$args->getOption('max-jobs'),
            (int)$args->getOption('max-runtime') * 1000,
            (int)$args->getOption('sleep'),
            function (array $outcome) use ($io): void {
                $job = $outcome['job'];
                $io->out(sprintf('%s %d %s attempt=%d', $outcome['result'], $job['id'], $job['job'], $job['attempts']));
            },
        );

        return static::CODE_SUCCESS;
    }
}
