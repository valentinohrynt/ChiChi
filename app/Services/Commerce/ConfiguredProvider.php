<?php
namespace App\Services\Commerce;

final class ConfiguredProvider implements ModelProvider
{
    public function next(array $input,array $tools,int $seconds,string $instructions): array
    {
        $provider=match(config('commerce.provider')){
            'openai'=>app(OpenAiProvider::class),
            'gemini'=>app(GeminiProvider::class),
            'openrouter'=>app(OpenRouterProvider::class),
            default=>throw new \InvalidArgumentException('Unknown AI provider.'),
        };
        return $provider->next($input,$tools,$seconds,$instructions);
    }
}
