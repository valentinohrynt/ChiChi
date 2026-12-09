<?php

namespace App\Services\Commerce;

use App\Services\Chatbot\ChatbotError;
use App\Services\Chatbot\ChatbotException;
use Illuminate\Http\Client\ConnectionException;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Log;

final class OpenAiProvider implements ModelProvider
{
    public function next(array $input, array $tools, int $seconds, string $instructions): array
    {
        $key = config('commerce.openai.key') ?? config('chatbot.openai.key');
        $model = config('commerce.openai.model') ?? config('chatbot.openai.model');
        if (! is_string($key) || trim($key) === '' || ! is_string($model) || trim($model) === '') {
            throw new ChatbotException(ChatbotError::OpenAiProviderError, 'Commerce agent configuration is incomplete.');
        }

        $started = hrtime(true);
        try {
            $response = Http::acceptJson()->withToken($key)->withOptions(['allow_redirects' => false])
            ->connectTimeout(min(5, $seconds))->timeout($seconds)
            ->post('https://api.openai.com/v1/responses', [
                'model' => $model,
                'store' => false,
                'include' => ['reasoning.encrypted_content'],
                'instructions' => $instructions,
                'input' => $input,
                'tools' => $tools,
                'tool_choice' => 'required',
                'parallel_tool_calls' => false,
                'reasoning' => ['effort' => AgentLimits::effort()],
                'max_output_tokens' => AgentLimits::outputTokens(),
            ]);
        } catch (ConnectionException $error) {
            throw new ChatbotException(ChatbotError::OpenAiTimeout, 'Commerce model connection timed out.', true, $error);
        }
        UsageMetrics::record('openai',$model,$response->status(),(int)((hrtime(true)-$started)/1_000_000),$response->json('usage.input_tokens'),$response->json('usage.output_tokens'));
        Log::info('Commerce model call', [
            'provider' => 'openai', 'model' => $model, 'effort' => AgentLimits::effort(),
            'http_status' => $response->status(),
            'duration_ms' => (int) ((hrtime(true) - $started) / 1_000_000),
            'input_tokens' => $response->json('usage.input_tokens'),
            'output_tokens' => $response->json('usage.output_tokens'),
            'reasoning_tokens' => $response->json('usage.output_tokens_details.reasoning_tokens'),
        ]);
        if ($response->status() === 429) {
            throw new ChatbotException(ChatbotError::OpenAiRateLimited, 'Commerce model rate limited.', true);
        }
        if ($response->serverError() || $response->status() === 408) {
            throw new ChatbotException(ChatbotError::OpenAiProviderError, 'Commerce model temporarily unavailable.', true);
        }
        if (! $response->successful() || $response->json('status') !== 'completed') {
            throw new ChatbotException(ChatbotError::OpenAiProviderError, 'Commerce agent request did not complete.');
        }
        $output = $response->json('output');
        if (! is_array($output) || ! array_is_list($output)) {
            throw new ChatbotException(ChatbotError::PlannerInvalidOutput, 'Invalid commerce agent output.');
        }
        $calls = array_values(array_filter($output, static fn ($item) => is_array($item) && ($item['type'] ?? null) === 'function_call'));
        if (count($calls) !== 1) {
            throw new ChatbotException(ChatbotError::PlannerInvalidOutput, 'Expected exactly one commerce tool call.');
        }

        return [$output, $calls[0]];
    }
}
