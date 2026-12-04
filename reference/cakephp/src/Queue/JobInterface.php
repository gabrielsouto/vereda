<?php
declare(strict_types=1);

namespace App\Queue;

/**
 * Job da fila, como Cake\Queue\Job\JobInterface: recebe o payload já
 * decodificado e a linha do job, com as tentativas.
 */
interface JobInterface
{
    /**
     * @param array<string, mixed> $payload
     * @param array<string, mixed> $job
     */
    public function execute(array $payload, array $job): void;
}
