<?php
declare(strict_types=1);

namespace App\Policy;

use App\Model\Entity\Article;
use Authorization\IdentityInterface;

/**
 * A ArticlePolicy do tutorial: só o autor edita e exclui.
 */
class ArticlePolicy
{
    public function canViewInAdmin(IdentityInterface $user, Article $article): bool
    {
        return $this->isAuthor($user, $article);
    }

    public function canEdit(IdentityInterface $user, Article $article): bool
    {
        return $this->isAuthor($user, $article);
    }

    public function canDelete(IdentityInterface $user, Article $article): bool
    {
        return $this->isAuthor($user, $article);
    }

    protected function isAuthor(IdentityInterface $user, Article $article): bool
    {
        return $article->user_id === $user->getIdentifier();
    }
}
