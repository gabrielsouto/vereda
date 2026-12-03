<?php
declare(strict_types=1);

namespace App\Model\Table;

use App\Model\Entity\Article;
use Cake\Event\EventInterface;
use Cake\ORM\Query\SelectQuery;

final class LiaArticlesTable extends ArticlesTable
{
    public function initialize(array $config): void
    {
        parent::initialize($config);
        $this->setTable('articles');
        $this->setEntityClass(Article::class);
    }

    public function beforeFind(EventInterface $event, SelectQuery $query): void
    {
        $lia = $this->getAssociation('Users')->getTarget()->subquery()->select(['id'])
            ->where(['email' => 'lia@example.org']);
        $query->where([$this->aliasField('user_id') . ' IN' => $lia]);
    }
}
