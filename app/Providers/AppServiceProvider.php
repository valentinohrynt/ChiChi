<?php
namespace App\Providers;

use App\Services\Commerce\{ModelProvider, OpenAiProvider, GeminiProvider, OpenRouterProvider};
use Illuminate\Support\ServiceProvider;

class AppServiceProvider extends ServiceProvider
{
    public function register(): void
    {
        $this->app->bind(ModelProvider::class, fn ($app) => match (config('commerce.provider')) {
            'openai' => $app->make(OpenAiProvider::class),
            'gemini' => $app->make(GeminiProvider::class),
            'openrouter' => $app->make(OpenRouterProvider::class),
            default => throw new \InvalidArgumentException('Unknown AI provider.'),
        });
    }
}
