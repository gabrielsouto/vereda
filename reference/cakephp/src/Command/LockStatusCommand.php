<?php
declare(strict_types=1);

namespace App\Command;

use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;
use Cake\Lock\Lock;

final class LockStatusCommand extends Command
{
    public static function defaultName(): string
    {
        return 'lock status';
    }

    public static function getDescription(): string
    {
        return 'Informa se o recurso está com um titular.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addArgument('resource', ['help' => 'Nome do recurso', 'required' => true]);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $io->out(Lock::isLocked((string)$args->getArgument('resource')) ? 'locked' : 'free');

        return static::CODE_SUCCESS;
    }
}
