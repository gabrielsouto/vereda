<?php
declare(strict_types=1);

namespace App\Controller;

use App\Model\Table\LocalizedArticlesTable;
use Cake\Event\EventInterface;
use Cake\View\JsonView;

final class TranslationsController extends AppController
{
    private const LOCALE_PATTERN = '/^[a-z]{2}(_[A-Z]{2})?\z/';

    public function beforeFilter(EventInterface $event): void
    {
        parent::beforeFilter($event);
        $this->Authentication->allowUnauthenticated(['view']);
    }

    public function view(string $slug): void
    {
        $locale = $this->request->getQuery('locale') ?: LocalizedArticlesTable::DEFAULT_LOCALE;
        $include = $this->request->getQuery('include', '');
        if (!is_string($include) || !is_string($locale)) {
            $this->invalid('locale', 'Idioma inválido');

            return;
        }
        $include = $include === '' ? [] : explode(',', $include);
        foreach (array_merge($include, [$locale]) as $language) {
            if (!preg_match(self::LOCALE_PATTERN, $language)) {
                $this->invalid('locale', 'Idioma inválido');

                return;
            }
        }
        $table = $this->fetchTable('LocalizedArticles');
        $table->getBehavior('Translate')->setLocale(LocalizedArticlesTable::DEFAULT_LOCALE);
        $fallback = LocalizedArticlesTable::FALLBACK_LOCALE;
        $article = $table->find('translations', locales: array_unique(array_merge($include, [$locale, $fallback])))
            ->where(['LocalizedArticles.slug' => $slug])->first();
        if ($article === null) {
            $this->notFound();

            return;
        }
        $translations = $article->get('_translations') ?? [];
        $requested = [];
        foreach ($include as $language) {
            if (isset($translations[$language])) {
                $requested[$language] = ['title' => $translations[$language]->title];
            }
        }
        $title = $article->title;
        if ($locale !== LocalizedArticlesTable::DEFAULT_LOCALE) {
            $title = $translations[$locale]->title ?? $translations[$fallback]->title ?? $title;
        }
        $this->json(['id' => (int)$article->id, 'title' => $title, 'translations' => (object)$requested]);
    }

    public function save(): void
    {
        $slug = $this->request->getData('slug');
        $articles = $this->fetchTable('Articles');
        $article = is_string($slug) ? $articles->findBySlug($slug)->first() : null;
        if ($article === null) {
            $this->notFound();

            return;
        }
        $this->Authorization->authorize($article, 'edit');
        $input = $this->request->getData('translations');
        if (!is_array($input) || !$input) {
            $this->invalid('translations', 'Informe as traduções');

            return;
        }
        ksort($input);
        $titles = [];
        foreach ($input as $locale => $fields) {
            if (!is_string($locale) || !preg_match(self::LOCALE_PATTERN, $locale) || $locale === LocalizedArticlesTable::DEFAULT_LOCALE) {
                $this->invalid('locale', 'Idioma inválido');

                return;
            }
            $validated = $articles->newEntity(is_array($fields) ? $fields : []);
            if ($validated->hasErrors()) {
                $this->json(['errors' => $validated->getErrors()], 422);

                return;
            }
            $titles[$locale] = $validated->title;
        }
        $this->fetchTable('LocalizedArticles')->saveTranslations((int)$article->id, $titles);
        $this->json(['id' => (int)$article->id]);
    }

    private function invalid(string $field, string $message): void
    {
        $this->json(['errors' => [$field => ['translation' => $message]]], 422);
    }

    private function notFound(): void
    {
        $this->json(['error' => 'Recurso não encontrado'], 404);
    }

    private function json(array $data, int $status = 200): void
    {
        $this->setResponse($this->getResponse()->withStatus($status));
        $this->set('result', $data);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
