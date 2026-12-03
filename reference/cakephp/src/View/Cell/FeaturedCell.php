<?php
declare(strict_types=1);

namespace App\View\Cell;

use Cake\View\Cell;

final class FeaturedCell extends Cell
{
    public function display(): void
    {
        $article = $this->fetchTable('Articles')->find()->where(['Articles.id' => 10])->first();
        $this->set('article', $article);
    }
}
