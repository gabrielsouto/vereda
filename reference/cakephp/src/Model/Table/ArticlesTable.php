<?php
declare(strict_types=1);

namespace App\Model\Table;

use ArrayObject;
use Cake\Datasource\EntityInterface;
use Cake\Event\EventInterface;
use Cake\ORM\RulesChecker;
use Cake\ORM\Table;
use Cake\Utility\Text;
use Cake\Validation\Validator;

class ArticlesTable extends Table
{
    public function initialize(array $config): void
    {
        parent::initialize($config);
        $this->belongsTo('Users')->setForeignKey('user_id')->setJoinType('INNER');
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

        $validator
            ->requirePresence('user_id', 'create', 'Campo obrigatório')
            ->notEmptyString('user_id', 'Informe o autor')
            ->integer('user_id', 'Informe um número inteiro');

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
}
