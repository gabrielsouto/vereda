<?php
declare(strict_types=1);

namespace App\Model\Table;

use ArrayObject;
use Cake\Datasource\EntityInterface;
use Cake\Event\EventInterface;
use Cake\ORM\Query\SelectQuery;
use Cake\ORM\RulesChecker;
use Cake\ORM\Table;
use Cake\Utility\Text;
use Cake\Validation\Validator;

class ArticlesTable extends Table
{
    public function initialize(array $config): void
    {
        parent::initialize($config);
        $this->addBehavior('Timestamp');
        $this->belongsTo('Users')->setForeignKey('user_id')->setJoinType('INNER');
        $this->belongsToMany('Tags', ['sort' => ['Tags.title' => 'ASC']]);
        $this->addBehavior('CounterCache', ['Users' => ['article_count']]);
    }

    public function validationDefault(Validator $validator): Validator
    {
        // Para no primeiro erro de cada campo, como o NewEntity da versão Go.
        $validator->setStopOnFailure();

        $validator
            ->requirePresence('title', 'create', 'Campo obrigatório')
            ->notEmptyString('title', 'Informe o título')
            ->scalar('title', 'Informe um texto')
            ->minLength('title', 10, 'O título precisa de pelo menos 10 caracteres')
            ->maxLength('title', 200, 'O título pode ter no máximo 200 caracteres');

        // user_id não vem do formulário: o controller usa o usuário logado.

        return $validator;
    }

    public function buildRules(RulesChecker $rules): RulesChecker
    {
        $rules->add($rules->existsIn('user_id', 'Users', 'Autor inexistente'));
        $rules->add($rules->isUnique(['slug'], 'Já existe um artigo com este slug'));

        return $rules;
    }

    /**
     * O tutorial gera o slug em beforeSave, que roda depois das regras.
     * Em beforeRules, o isUnique() já enxerga o slug calculado.
     */
    public function beforeRules(EventInterface $event, EntityInterface $entity, ArrayObject $options, string $operation): void
    {
        if ($entity->isNew() && !$entity->get('slug')) {
            $entity->set('slug', substr(strtolower(Text::slug((string)$entity->get('title'))), 0, 191));
        }
    }

    /**
     * O _buildTags() do tutorial, quando tag_string veio na requisição.
     * Diferente do tutorial, tag_string vazio remove as tags, e "Go" reaproveita "go".
     */
    public function beforeSave(EventInterface $event, EntityInterface $entity, ArrayObject $options): void
    {
        if ($entity->isDirty('tag_string')) {
            $entity->set('tags', $this->buildTags((string)$entity->get('tag_string')));
        }
    }

    /**
     * @return array<\App\Model\Entity\Tag>
     */
    protected function buildTags(string $tagString): array
    {
        $titles = [];
        foreach (explode(',', $tagString) as $part) {
            $title = trim($part);
            $seen = array_map('mb_strtolower', $titles);
            if ($title === '' || in_array(mb_strtolower($title), $seen, true)) {
                continue;
            }
            $titles[] = $title;
        }
        if (!$titles) {
            return [];
        }

        $lowered = array_map('mb_strtolower', $titles);
        $existing = $this->Tags->find()
            ->where(fn ($exp, $query) => $exp->in($query->func()->lower(['Tags.title' => 'identifier']), $lowered))
            ->all()
            ->toList();

        $out = [];
        foreach ($titles as $title) {
            $found = null;
            foreach ($existing as $tag) {
                if (mb_strtolower($tag->title) === mb_strtolower($title)) {
                    $found = $tag;
                    break;
                }
            }
            $out[] = $found ?? $this->Tags->newEntity(['title' => $title]);
        }

        return $out;
    }

    /**
     * O find('tagged') do tutorial: artigos com alguma das tags ou, sem tags,
     * os artigos sem nenhuma. Usa subconsultas na junção, como a versão Go.
     */
    public function findTagged(SelectQuery $query, array $tags = []): SelectQuery
    {
        $linked = $this->Tags->junction()->find()->select(['ArticlesTags.article_id']);
        if (!$tags) {
            return $query->where(['Articles.id NOT IN' => $linked]);
        }
        $linked
            ->innerJoin(['Tags' => 'tags'], ['Tags.id = ArticlesTags.tag_id'])
            ->where(['Tags.title IN' => $tags]);

        return $query->where(['Articles.id IN' => $linked]);
    }

    public function findOwnedBy(SelectQuery $query, string $email): SelectQuery
    {
        $users = $this->Users->find()->select(['Users.id'])->where(['Users.email' => $email]);

        return $query->where(['Articles.user_id IN' => $users]);
    }
}
