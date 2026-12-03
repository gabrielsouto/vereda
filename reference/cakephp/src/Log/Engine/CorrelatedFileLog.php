<?php
declare(strict_types=1);

namespace App\Log\Engine;

use App\Log\RequestContext;
use Cake\Log\Engine\FileLog;
use Stringable;

/**
 * FileLog que acrescenta request_id e o escopo a cada linha e mascara
 * credenciais, como o logging.Router do Go.
 */
final class CorrelatedFileLog extends FileLog
{
    public const MASKED = 'xxxxx';

    public static function mask(string $text): string
    {
        $text = (string)preg_replace('#(://[^:/@\s]+:)[^@\s]+@#', '${1}' . self::MASKED . '@', $text);

        return (string)preg_replace(
            '/\b((?:pass(?:word|wd)?|secret|token|api[_-]?key|salt)[A-Za-z_]*)=([^&\s"\']+)/i',
            '$1=' . self::MASKED,
            $text,
        );
    }

    public function log($level, Stringable|string $message, array $context = []): void
    {
        $text = self::mask($this->interpolate($message, $context));
        if (RequestContext::$id !== null && !str_contains($text, 'request_id=')) {
            $text .= ' request_id=' . RequestContext::$id;
        }
        $scope = (array)($context['scope'] ?? []);
        if ($scope) {
            // O QueryLogger usa os escopos queriesLog e cake.database.queries;
            // o canal publicado é o último, o que a configuração escolhe.
            $text .= ' channel=' . end($scope);
        }
        parent::log($level, $text);
    }
}
