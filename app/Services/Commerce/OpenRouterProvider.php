<?php

namespace App\Services\Commerce;

use App\Services\Chatbot\ChatbotError;
use App\Services\Chatbot\ChatbotException;
use Illuminate\Http\Client\ConnectionException;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Log;
use InvalidArgumentException;

final class OpenRouterProvider implements ModelProvider
{
    public static function validModel(mixed $model): bool
    {
        return is_string($model) && preg_match('/\A[a-z0-9][a-z0-9._-]{0,79}\/[a-z0-9][a-z0-9._-]{0,119}\z/iD', $model) === 1
            && ! str_starts_with(strtolower($model), 'openrouter/');
    }

    public static function configured(): bool
    {
        return is_string(config('commerce.openrouter.key')) && trim(config('commerce.openrouter.key')) !== ''
            && self::validModel(config('commerce.openrouter.model'))
            && in_array(config('commerce.openrouter.sort'), ['price', 'latency', 'throughput'], true)
            && in_array(config('commerce.openrouter.effort'), ['none', 'minimal', 'low', 'medium', 'high', 'max', 'xhigh'], true);
    }

    public function next(array $input, array $tools, int $seconds, string $instructions): array
    {
        if (! self::configured()) {
            throw new ChatbotException(ChatbotError::OpenAiProviderError, 'OpenRouter configuration is incomplete.');
        }
        $model = config('commerce.openrouter.model');
        $messages = $this->messages($input, $instructions);
        $declarations = array_map(static fn ($tool) => [
            'type' => 'function', 'function' => [
                'name' => $tool['name'], 'description' => $tool['description'],
                'parameters' => $tool['parameters'],
            ],
        ], $tools);
        $routing = [
            'sort' => config('commerce.openrouter.sort'),
            'require_parameters' => true,
            'data_collection' => 'deny',
            'zdr' => true,
        ];
        // Optional explicit inference provider. Do not silently route elsewhere when pinned.
        $only = trim((string) config('commerce.openrouter.only', ''));
        if ($only !== '') {
            $routing['only'] = [$only];
            $routing['allow_fallbacks'] = false;
        }
        $started = hrtime(true);
        try {
            $response = Http::acceptJson()->withToken(config('commerce.openrouter.key'))
                ->withOptions(['allow_redirects' => false])->connectTimeout(min(5, $seconds))->timeout($seconds)
                ->post('https://openrouter.ai/api/v1/chat/completions', [
                    'model' => $model,
                    'messages' => $messages,
                    'tools' => $declarations,
                    'tool_choice' => 'required',
                    'parallel_tool_calls' => false,
                    'stream' => false,
                    'reasoning' => ['effort' => AgentLimits::effort(), 'exclude' => false],
                    'max_tokens' => AgentLimits::outputTokens(),
                    'provider' => $routing,
                ]);
        } catch (ConnectionException $error) {
            Log::warning('Commerce model connection failed', [
                'provider' => 'openrouter', 'model' => $model, 'effort' => AgentLimits::effort(),
                'request_timeout_seconds' => $seconds, 'duration_ms' => (int) ((hrtime(true) - $started) / 1_000_000),
            ]);
            throw new ChatbotException(ChatbotError::OpenAiTimeout, 'OpenRouter connection timed out.', true, $error);
        }
        UsageMetrics::record('openrouter',$model,$response->status(),(int)((hrtime(true)-$started)/1_000_000),$response->json('usage.prompt_tokens'),$response->json('usage.completion_tokens'),$response->json('usage.cost'));
        Log::info('Commerce model call', [
            'provider' => 'openrouter', 'model' => $model, 'effort' => AgentLimits::effort(),
            'inference_provider' => $response->json('provider'),
            'http_status' => $response->status(), 'request_timeout_seconds' => $seconds,
            'duration_ms' => (int) ((hrtime(true) - $started) / 1_000_000),
            'input_tokens' => $response->json('usage.prompt_tokens'),
            'output_tokens' => $response->json('usage.completion_tokens'),
            'reasoning_tokens' => $response->json('usage.completion_tokens_details.reasoning_tokens'),
            'cached_input_tokens' => $response->json('usage.prompt_tokens_details.cached_tokens'),
            'cost_usd' => $response->json('usage.cost'),
        ]);
        if ($response->status() === 429) {
            throw new ChatbotException(ChatbotError::OpenAiRateLimited, 'OpenRouter rate limited.', true);
        }
        if ($response->serverError() || $response->status() === 408) {
            throw new ChatbotException(ChatbotError::OpenAiProviderError, 'OpenRouter temporarily unavailable.', true);
        }
        if (! $response->successful() || $response->json('error') !== null) {
            throw new ChatbotException(ChatbotError::OpenAiProviderError, 'OpenRouter request failed.');
        }

        // Preserve native objects and signed reasoning blocks. Never expose them to the customer.
        $body = json_decode($response->body());
        $choices = $body->choices ?? null;
        $choice = is_array($choices) && count($choices) === 1 ? $choices[0] : null;
        $message = $choice->message ?? null;
        $calls = $message->tool_calls ?? null;
        if (($choice->finish_reason ?? null) !== 'tool_calls' || isset($choice->error)
            || ($message->role ?? null) !== 'assistant' || ! is_array($calls) || count($calls) !== 1) {
            throw new ChatbotException(ChatbotError::PlannerInvalidOutput, 'OpenRouter must complete exactly one tool call.');
        }
        $native = $calls[0];
        if (($native->type ?? null) !== 'function' || ! is_string($native->id ?? null)
            || $native->id === '' || strlen($native->id) > 200
            || ! is_string($native->function->name ?? null) || ! is_string($native->function->arguments ?? null)
            || strlen($native->function->arguments) > 6000) {
            throw new ChatbotException(ChatbotError::PlannerInvalidOutput, 'Invalid OpenRouter tool call.');
        }
        if (! in_array($native->function->name, array_column($tools, 'name'), true)) {
            throw new ChatbotException(ChatbotError::PlannerInvalidOutput, 'OpenRouter proposed an unavailable tool.');
        }
        $replay = ['role' => 'assistant', 'content' => $message->content ?? null, 'tool_calls' => $calls];
        foreach (['reasoning', 'reasoning_details', 'annotations'] as $field) {
            if (isset($message->{$field})) {
                $replay[$field] = $message->{$field};
            }
        }
        $call = [
            'type' => 'function_call', 'call_id' => $native->id,
            'name' => $native->function->name, 'arguments' => $native->function->arguments,
            'openrouter_message' => $replay,
        ];

        return [[$call], $call];
    }

    private function messages(array $input, string $instructions): array
    {
        $messages = [['role' => 'system', 'content' => $instructions."\nReturn exactly one function call at a time. Use every required argument and no extra arguments. Never emit a final text answer."]];
        $pending = null;
        foreach ($input as $entry) {
            if (($entry['role'] ?? null) === 'user' && $pending === null) {
                $content = [];
                foreach ($entry['content'] as $part) {
                    $content[] = match ($part['type'] ?? null) {
                        'input_text' => ['type' => 'text', 'text' => $part['text']],
                        'input_image' => ['type' => 'image_url', 'image_url' => ['url' => $part['image_url']]],
                        'input_file' => ['type' => 'file', 'file' => ['filename' => $part['filename'], 'file_data' => $part['file_data']]],
                        default => throw new InvalidArgumentException('Unsupported OpenRouter input part.'),
                    };
                }
                $messages[] = ['role' => 'user', 'content' => $content];
            } elseif (($entry['type'] ?? null) === 'function_call' && $pending === null && isset($entry['openrouter_message'])) {
                $messages[] = $entry['openrouter_message'];
                $pending = $entry['call_id'];
            } elseif (($entry['type'] ?? null) === 'function_call_output' && $pending !== null
                && ($entry['call_id'] ?? null) === $pending) {
                $messages[] = ['role' => 'tool', 'tool_call_id' => $pending, 'content' => $entry['output']];
                $pending = null;
            } else {
                throw new InvalidArgumentException('Invalid OpenRouter conversation replay.');
            }
        }
        if ($pending !== null || count($messages) < 2) {
            throw new InvalidArgumentException('Incomplete OpenRouter conversation replay.');
        }

        return $messages;
    }
}
