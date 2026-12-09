<?php

namespace App\Services\Commerce;

final class AgentLimits
{
    public static function effort(): string
    {
        if (config('commerce.provider') === 'openrouter') {
            return (string) config('commerce.openrouter.effort', 'high');
        }
        $effort = config('commerce.provider') === 'gemini'
            ? config('commerce.gemini.thinking_level', 'medium') : config('commerce.reasoning_effort', 'medium');

        return in_array($effort, ['low', 'medium', 'high'], true) ? $effort : 'medium';
    }

    public static function timeout(): int
    {
        if (config('commerce.provider') === 'openrouter') {
            return max(5, min(120, (int) config('commerce.openrouter.timeout', 120)));
        }
        if (config('commerce.provider') === 'gemini') {
            return max(5, min(120, (int) config('commerce.gemini.timeout', 120)));
        }

        return max(5, min(45, (int) (config('commerce.openai.timeout') ?? config('chatbot.openai.timeout', 30))));
    }

    public static function outputTokens(): int
    {
        if (config('commerce.provider') === 'openrouter') {
            return max(1024, min(8192, (int) config('commerce.openrouter.max_output_tokens', 4096)));
        }
        return max(1024, min(8192, (int) (config('commerce.provider') === 'gemini' ? config('commerce.gemini.max_output_tokens', 4096) : (config('commerce.openai.max_output_tokens') ?? config('chatbot.openai.max_output_tokens', 4096)))));
    }

    public static function calls(): int
    {
        return max(2, min(8, (int) config('commerce.max_calls', 6)));
    }

    public static function deadline(): int
    {
        if (config('commerce.provider') === 'openrouter') {
            return max(20, min(180, (int) config('commerce.openrouter.deadline_seconds', 180)));
        }
        // Soft planning deadline, not an interrupt of in-flight local tools.
        // Leave a nominal 60s margin below the shared 240s customer job timeout.
        if (config('commerce.provider') === 'gemini') {
            return max(20, min(180, (int) config('commerce.gemini.deadline_seconds', 180)));
        }

        return max(20, min(100, (int) config('commerce.deadline_seconds', 90)));
    }
}
