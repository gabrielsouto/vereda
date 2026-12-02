<?php
declare(strict_types=1);

namespace App\Model\Entity;

use Cake\ORM\Entity;

class Article extends Entity
{
    // id e slug não podem vir do corpo da requisição.
    protected array $_accessible = [
        'title' => true,
        'tag_string' => true,
    ];

    // O slug serve aos links HTML. As datas são gravadas pelo behavior da Table.
    protected array $_hidden = ['slug', 'created', 'modified'];

    /**
     * Campo virtual do tutorial: as tags separadas por ", ".
     */
    protected function _getTagString(): string
    {
        if (isset($this->_fields['tag_string'])) {
            return $this->_fields['tag_string'];
        }
        if (empty($this->tags)) {
            return '';
        }

        return implode(', ', array_map(fn ($tag) => $tag->title, $this->tags));
    }
}
