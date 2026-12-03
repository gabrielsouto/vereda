<?php
declare(strict_types=1);

namespace App\Command;

use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;
use Cake\Lock\AcquiredLock;
use Cake\Lock\Lock;

/**
 * Reconstrói o AcquiredLock a partir do token, como lock.Locker.Claim no Go.
 */
final class LockReleaseCommand extends Command
{
    public static function defaultName(): string
    {
        return 'lock release';
    }

    public static function getDescription(): string
    {
        return 'Libera o lock com o token do titular.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addArgument('resource', ['help' => 'Nome do recurso', 'required' => true])
            ->addOption('token', ['help' => 'Token devolvido na aquisição', 'default' => '']);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $lock = new AcquiredLock(
            (string)$args->getArgument('resource'),
            (string)$args->getOption('token'),
            0,
            microtime(true),
            Lock::engine('default'),
        );
        $io->out($lock->release() ? 'released' : 'release refused');

        return static::CODE_SUCCESS;
    }
}
