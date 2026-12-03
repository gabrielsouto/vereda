<?php
declare(strict_types=1);

namespace App\Model\Table;

use App\Model\Entity\Article;
use Cake\ORM\Table;

final class LocalizedArticlesTable extends Table
{
    public const DEFAULT_LOCALE = 'pt';
    public const FALLBACK_LOCALE = 'en';

    public function initialize(array $config): void
    {
        parent::initialize($config);
        $this->setTable('articles');
        $this->setEntityClass(Article::class);
        $this->addBehavior('Translate', [
            'fields' => ['title'],
            'translationTable' => 'ArticlesTranslations',
            'defaultLocale' => self::DEFAULT_LOCALE,
        ]);
    }

    /** @param array<string, string> $titles */
    public function saveTranslations(int $id, array $titles): void
    {
        $this->getConnection()->transactional(function ($connection) use ($id, $titles): void {
            $connection->execute('UPDATE articles SET title = title WHERE id = :id', ['id' => $id], ['id' => 'integer']);
            foreach ($titles as $locale => $title) {
                $this->getBehavior('Translate')->setLocale($locale);
                $article = $this->get($id);
                $article->set('title', $title);
                $article->setDirty('title', true);
                $this->saveOrFail($article, ['atomic' => false]);
            }
        });
    }
}
