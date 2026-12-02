<?php
declare(strict_types=1);

namespace App\Model;

final class EntradaInvalida extends \RuntimeException
{
    public function __construct(public readonly array $erros)
    {
        parent::__construct('Campos inválidos');
    }

    public static function campo(string $campo, string $mensagem): self
    {
        return new self([$campo => ['invalido' => $mensagem]]);
    }
}
