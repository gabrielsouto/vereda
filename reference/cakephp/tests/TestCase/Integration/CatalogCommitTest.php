<?php
declare(strict_types=1);

namespace App\Test\TestCase\Integration;

use App\Model\Table\ArticlesTable;
use Cake\Datasource\ConnectionManager;
use Cake\Event\EventList;
use Cake\Log\Log;
use Cake\Mailer\Mailer;
use Cake\TestSuite\EmailTrait;
use Cake\TestSuite\LogTestTrait;
use Cake\TestSuite\TestCase;

final class CatalogCommitTest extends TestCase
{
    use EmailTrait;
    use LogTestTrait;

    public function testRecordsCommitLogAndMessage(): void
    {
        $this->setupLog('info');
        $connection = ConnectionManager::get('test');
        $articles = new ArticlesTable(['connection' => $connection, 'alias' => 'Articles', 'table' => 'articles']);
        $manager = $articles->getEventManager();
        $manager->setEventList(new EventList());
        $manager->on('Model.afterSaveCommit', function ($event, $article) use ($connection): void {
            $this->assertFalse($connection->inTransaction());
            Log::info('Pauta confirmada');
            (new Mailer())->setTo('lia@example.org')->setFrom('redacao@example.org')
                ->setSubject($article->title)->deliver('Pauta confirmada');
        });
        $title = 'Pauta confirmada para a suíte';
        $article = $articles->newEntity(['title' => $title]);
        $article->set('user_id', 7);
        try {
            $articles->saveOrFail($article);
            $this->assertEventFired('Model.afterSaveCommit', $manager);
            $this->assertLogMessage('info', 'Pauta confirmada');
            $this->assertMailCount(1);
            $this->assertMailSentTo('lia@example.org');
            $this->assertMailSubjectContains($title);
        } finally {
            if ($article->id !== null) {
                $articles->deleteOrFail($article);
            }
        }
    }
}
