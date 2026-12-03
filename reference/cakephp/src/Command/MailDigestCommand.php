<?php
declare(strict_types=1);

namespace App\Command;

use Cake\Command\Command;
use Cake\Console\Arguments;
use Cake\Console\ConsoleIo;
use Cake\Console\ConsoleOptionParser;
use Cake\Mailer\MailerAwareTrait;
use Cake\Mailer\Transport\DebugTransport;
use Cake\Network\Exception\SocketException;

/**
 * Envia o resumo do catálogo, como "mail digest" no console Go. A falha do
 * transporte SMTP vira erro do comando.
 */
final class MailDigestCommand extends Command
{
    use MailerAwareTrait;

    public static function defaultName(): string
    {
        return 'mail digest';
    }

    public static function getDescription(): string
    {
        return 'Envia o resumo do catálogo por e-mail.';
    }

    public function buildOptionParser(ConsoleOptionParser $parser): ConsoleOptionParser
    {
        return $parser->setDescription(static::getDescription())
            ->addArgument('to', ['help' => 'Destinatário', 'required' => true])
            ->addOption('name', ['help' => 'Nome do destinatário', 'default' => ''])
            ->addOption('cc', ['help' => 'Cópias, separadas por vírgula', 'default' => ''])
            ->addOption('bcc', ['help' => 'Cópias ocultas, separadas por vírgula', 'default' => '']);
    }

    public function execute(Arguments $args, ConsoleIo $io): int
    {
        $articles = [];
        foreach ($this->fetchTable('Articles')->find()->orderBy(['Articles.id' => 'ASC'])->all() as $article) {
            $articles[] = ['id' => (int)$article->id, 'title' => (string)$article->title];
        }
        $list = static fn(string $option): array => array_values(array_filter(
            array_map('trim', explode(',', (string)$args->getOption($option))),
            static fn(string $email): bool => $email !== '',
        ));
        $to = (string)$args->getArgument('to');
        $cc = $list('cc');
        $bcc = $list('bcc');
        $mailer = $this->getMailer('Catalog');
        try {
            $result = $mailer->send('digest', [$to, (string)$args->getOption('name'), $articles, $cc, $bcc]);
        } catch (SocketException $error) {
            $io->err('envio do resumo: ' . $error->getMessage());

            return static::CODE_ERROR;
        }
        if ($mailer->getTransport() instanceof DebugTransport) {
            $io->out($result['headers'] . "\r\n\r\n" . $result['message']);
        }
        $io->out(sprintf('sent %d recipient(s)', count(array_unique([$to, ...$cc, ...$bcc]))));

        return static::CODE_SUCCESS;
    }
}
