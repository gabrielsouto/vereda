<?php
declare(strict_types=1);

namespace App\Command;

use App\Queue\DatabaseQueue;
use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;

/**
 * Enfileira um job, como QueueManager::push() do cakephp/queue com as opções
 * delay e attempts.
 */
final class QueuePushCommand extends Command
{
    public static function defaultName(): string
    {
        return 'queue push';
    }

    public static function getDescription(): string
    {
        return 'Enfileira um job com payload JSON.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addArgument('job', ['help' => 'Nome do job', 'required' => true])
            ->addOption('payload', ['help' => 'Payload em JSON', 'default' => '{}'])
            ->addOption('queue', ['help' => 'Fila', 'default' => 'default'])
            ->addOption('delay', ['help' => 'Atraso antes da disponibilidade (segundos)', 'default' => '0'])
            ->addOption('attempts', ['help' => 'Limite de tentativas', 'default' => '3']);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $payload = json_decode((string)$args->getOption('payload'));
        if (json_last_error() !== JSON_ERROR_NONE) {
            $io->err('--payload não é JSON válido: ' . json_last_error_msg());

            return static::CODE_ERROR;
        }
        $attempts = (int)$args->getOption('attempts');
        $delay = (int)$args->getOption('delay');
        if ($attempts <= 0 || $delay < 0) {
            $io->err('--attempts espera um inteiro positivo e --delay, segundos não negativos');

            return static::CODE_ERROR;
        }
        $id = (new DatabaseQueue())->push(
            (string)$args->getOption('queue'),
            (string)$args->getArgument('job'),
            (string)json_encode($payload, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE),
            DatabaseQueue::now() + $delay * 1000,
            $attempts,
        );
        $io->out("pushed {$id}");

        return static::CODE_SUCCESS;
    }
}
