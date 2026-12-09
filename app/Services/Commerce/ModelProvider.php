<?php

namespace App\Services\Commerce;

interface ModelProvider
{
    /** Return the normalized replay entries and exactly one proposed tool call. */
    public function next(array $input, array $tools, int $seconds, string $instructions): array;
}
