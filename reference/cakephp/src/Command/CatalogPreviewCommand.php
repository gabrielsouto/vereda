<?php
declare(strict_types=1);

namespace App\Command;

use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;

final class CatalogPreviewCommand extends Command
{
    public static function defaultName(): string
    {
        return 'catalog preview';
    }

    public static function getDescription(): string
    {
        return 'Escolhe o autor e executa a listagem.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addArgument('author', ['help' => 'Autor do catálogo', 'choices' => CatalogListCommand::AUTHORS])
            ->addOption('format', ['help' => 'Formato da saída', 'default' => 'text', 'choices' => CatalogListCommand::FORMATS]);
    }

    public function execute(Arguments $args, ConsoleIo $io): ?int
    {
        $author = $args->getArgument('author') ?? $io->ask('Autor (all, lia, rui)');
        if ($author === '') {
            $io->err('Autor ausente.');

            return static::CODE_ERROR;
        }

        return $this->executeCommand(CatalogListCommand::class, [$author, '--format', $args->getOption('format')], $io);
    }
}
