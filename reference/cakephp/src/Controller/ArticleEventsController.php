<?php
declare(strict_types=1);

namespace App\Controller;

use Cake\Event\Event;
use Cake\Event\EventInterface;
use Cake\Log\Log;
use Cake\ORM\Query\SelectQuery;
use Cake\View\JsonView;
use Throwable;

final class ArticleEventsController extends AppController
{
    private const BEFORE_PUBLISH = 'CMS.beforePublish';

    public function run(): void
    {
        $articles = $this->fetchTable('Articles');
        $in = (array)$this->request->getData();
        $article = $articles->newEntity(array_intersect_key($in, ['title' => true, 'tag_string' => true]));
        if ($article->hasErrors()) {
            $this->json(['errors' => $article->getErrors()], 422);

            return;
        }
        if (!is_string($article->tag_string) || $article->tag_string === '') {
            $this->json(['errors' => ['tag_string' => ['event' => 'Informe uma tag para a gravação com vínculos']]], 422);

            return;
        }
        $article->user_id = (int)$this->request->getAttribute('identity')->getIdentifier();
        $trace = [];
        $events = $this->getEventManager();
        $events->on(self::BEFORE_PUBLISH, ['priority' => 10], static function () use (&$trace): void {
            $trace[] = 'audit';
        });
        $removed = static function () use (&$trace): void {
            $trace[] = 'removed';
        };
        $events->on(self::BEFORE_PUBLISH, ['priority' => 5], $removed);
        $events->off(self::BEFORE_PUBLISH, $removed);
        $events->on(self::BEFORE_PUBLISH, ['priority' => 1], static function (EventInterface $event, bool $stop) use (&$trace): void {
            $trace[] = 'guard';
            if ($stop) {
                $event->stopPropagation();
            }
        });
        $dispatched = $events->dispatch(new Event(self::BEFORE_PUBLISH, $this, ['stop' => ($in['stop'] ?? false) === true]));
        if ($dispatched->isStopped()) {
            $this->json(['outcome' => 'blocked', 'trace' => $trace]);

            return;
        }

        $tableEvents = $articles->getEventManager();
        foreach (['Model.beforeRules', 'Model.afterRules', 'Model.beforeSave', 'Model.afterSave', 'Model.afterSaveCommit'] as $name) {
            $tableEvents->on($name, ['priority' => 20], static function (EventInterface $event) use (&$trace): void {
                $trace[] = $event->getName();
            });
        }
        try {
            $articles->saveOrFail($article);
        } catch (Throwable $err) {
            Log::error($err->getMessage());
            $this->json(['outcome' => 'rolled_back', 'trace' => $trace]);

            return;
        }

        $tableEvents->on('Model.beforeFind', static function (EventInterface $event, SelectQuery $query) use (&$trace, $article): void {
            $trace[] = $event->getName();
            $query->where(['Articles.user_id' => $article->user_id]);
        });
        $articles->find()->where(['Articles.slug' => $article->slug])->firstOrFail();
        $this->json(['id' => (int)$article->id, 'slug' => $article->slug, 'outcome' => 'committed', 'trace' => $trace]);
    }

    private function json(array $data, int $status = 200): void
    {
        $this->setResponse($this->getResponse()->withStatus($status));
        $this->set('result', $data);
        $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'result');
    }
}
