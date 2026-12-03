<?php
declare(strict_types=1);

namespace App\Form;

final class FieldErrors
{
    public static function paths(array $tree, string $prefix = ''): array
    {
        $result = [];
        foreach ($tree as $name => $rules) {
            $path = $prefix . $name;
            if (is_array(reset($rules))) {
                $result += self::paths($rules, $path . '.');
            } else {
                $result[$path] = $rules;
            }
        }

        return $result;
    }
}
