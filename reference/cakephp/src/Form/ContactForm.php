<?php
declare(strict_types=1);

namespace App\Form;

use Cake\Form\Form;
use Cake\Form\Schema;
use Cake\Validation\Validator;

final class ContactForm extends Form
{
    private ?array $receipt = null;

    protected function _buildSchema(Schema $schema): Schema
    {
        return $schema->addField('sender.name', 'string')
            ->addField('sender.email', 'string')
            ->addField('message', 'text');
    }

    public function validationDefault(Validator $validator): Validator
    {
        $sender = new Validator();
        $this->text($sender, 'name', 'Informe seu nome');
        $this->text($sender, 'email', 'Informe seu e-mail')->add('email', 'email', [
            'rule' => static fn(string $value): bool => preg_match(
                '/\A[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+\z/',
                $value,
            ) === 1,
            'message' => 'Informe um e-mail válido',
        ]);

        $validator->setStopOnFailure()
            ->requirePresence('sender', 'create', 'Informe o remetente')
            ->notEmptyString('sender', 'Informe o remetente')
            ->add('sender', 'object', [
                'rule' => static fn(mixed $value): bool => is_array($value),
                'message' => 'Informe um objeto',
            ])
            ->addNested('sender', $sender);

        return $this->text($validator, 'message', 'Informe a mensagem')
            ->minLength('message', 10, 'A mensagem precisa de pelo menos 10 caracteres')
            ->maxLength('message', 500, 'A mensagem pode ter no máximo 500 caracteres');
    }

    private function text(Validator $validator, string $name, string $empty): Validator
    {
        return $validator->setStopOnFailure()
            ->requirePresence($name, 'create', 'Campo obrigatório')
            ->notEmptyString($name, $empty)
            ->add($name, 'scalar', [
                'rule' => static fn(mixed $value): bool => is_string($value),
                'message' => 'Informe um texto',
            ]);
    }

    protected function process(array $data): bool
    {
        $this->receipt = [
            'sender' => [
                'name' => $data['sender']['name'],
                'email' => $data['sender']['email'],
            ],
            'message_chars' => mb_strlen($data['message'], 'UTF-8'),
        ];

        return true;
    }

    public function receipt(): ?array
    {
        return $this->receipt;
    }
}
