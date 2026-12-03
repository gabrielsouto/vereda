<?php
declare(strict_types=1);

namespace App\Policy;

use Authorization\IdentityInterface;
use Cake\ORM\Query\SelectQuery;

final class ArticlesTablePolicy
{
    public function scopeOwned(IdentityInterface $user, SelectQuery $query): SelectQuery
    {
        return $query->where(['Articles.user_id' => $user->getIdentifier()]);
    }
}
