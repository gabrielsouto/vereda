<?php
declare(strict_types=1);

namespace App\Mailer;

use Cake\Mailer\Mailer;

/**
 * Resumo do catálogo, como mail.Digest no Go: texto e HTML pelos templates
 * digest, a lista de artigos em anexo e um cabeçalho próprio.
 */
final class CatalogMailer extends Mailer
{
    public static string $name = 'Catalog';

    /**
     * @param list<array{id: int, title: string}> $articles
     * @param list<string> $cc
     * @param list<string> $bcc
     */
    public function digest(string $email, ?string $name, array $articles, array $cc = [], array $bcc = []): void
    {
        $subject = sprintf('Resumo do catálogo: %d artigo(s)', count($articles));
        $tsv = "id\ttitle\n";
        foreach ($articles as $article) {
            $tsv .= $article['id'] . "\t" . $article['title'] . "\n";
        }
        $this->setFrom('cms@example.org', 'Vereda CMS')
            ->setReplyTo('editores@example.org', 'Editores')
            ->setTo($email, $name ?: null)
            ->setSubject($subject)
            ->setEmailFormat('both')
            ->addHeaders(['X-Vereda-Digest' => 'catalog'])
            ->setAttachments(['catalogo.tsv' => ['data' => $tsv, 'mimetype' => 'text/tab-separated-values']])
            ->setViewVars(['name' => $name ?: $email, 'subject' => $subject, 'articles' => $articles]);
        if ($cc) {
            $this->setCc($cc);
        }
        if ($bcc) {
            $this->setBcc($bcc);
        }
        $this->viewBuilder()->setTemplate('digest')->setLayout('digest');
    }
}
