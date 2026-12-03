<?php
declare(strict_types=1);

namespace App\Command;

use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;
use Cake\Lock\Lock;

/**
 * Adquire o lock, segura, confere a posse com refresh() e só então faz o
 * trabalho protegido, como o comando lock hold do CMS Go.
 */
final class LockHoldCommand extends Command
{
    public static function defaultName(): string
    {
        return 'lock hold';
    }

    public static function getDescription(): string
    {
        return 'Adquire o lock, segura e executa o trabalho protegido.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addArgument('resource', ['help' => 'Nome do recurso', 'required' => true])
            ->addOption('ttl', ['help' => 'Prazo do lock (segundos)', 'default' => '30'])
            ->addOption('hold', ['help' => 'Tempo segurando antes do trabalho (segundos)', 'default' => '0'])
            ->addOption('wait', ['help' => 'Espera máxima pela aquisição (segundos)', 'default' => '0'])
            ->addOption('work', ['help' => 'Arquivo onde o trabalho protegido acrescenta uma linha'])
            ->addOption('label', ['help' => 'Linha gravada pelo trabalho', 'default' => 'work']);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $resource = (string)$args->getArgument('resource');
        $ttl = (int)$args->getOption('ttl');
        $wait = (int)$args->getOption('wait');
        $lock = $wait > 0 ? Lock::acquireBlocking($resource, $ttl, $wait) : Lock::acquire($resource, $ttl);
        if ($lock === null) {
            $io->out('busy');

            return static::CODE_SUCCESS;
        }
        $io->out('acquired ' . $lock->getToken());
        sleep((int)$args->getOption('hold'));
        $work = $args->getOption('work');
        if (!$lock->refresh($ttl)) {
            $io->out('lost');
        } elseif (is_string($work) && $work !== '') {
            file_put_contents($work, $args->getOption('label') . "\n", FILE_APPEND | LOCK_EX);
            $io->out('worked');
        }
        $io->out($lock->release() ? 'released' : 'release refused');

        return static::CODE_SUCCESS;
    }
}
