<?php

namespace App\Services\Commerce;

use App\Services\Chatbot\ChatbotError;
use App\Services\Chatbot\ChatbotException;
use Illuminate\Http\Client\ConnectionException;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Log;
use InvalidArgumentException;
use stdClass;

final class GeminiProvider implements ModelProvider
{
    public static function validModel(mixed $model): bool
    {
        return is_string($model) && preg_match('/\Agemini-[a-z0-9][a-z0-9.-]{0,79}\z/D', $model) === 1;
    }

    public function next(array $input, array $tools, int $seconds, string $instructions): array
    {
        $key = config('services.gemini.key');
        $model = config('commerce.gemini.model');
        if (! is_string($key) || trim($key) === '' || ! self::validModel($model)) {
            throw new ChatbotException(ChatbotError::OpenAiProviderError, 'Gemini configuration is incomplete.');
        }

        $contents = $this->contents($input);
        $declarations = array_map(static fn ($tool) => [
            'name' => $tool['name'], 'description' => $tool['description'],
            'parametersJsonSchema' => $tool['parameters'],
        ], $tools);
        $started = hrtime(true);
        try {
            $response = Http::acceptJson()->withHeaders(['x-goog-api-key' => $key])
                ->withOptions(['allow_redirects' => false])->connectTimeout(min(5, $seconds))->timeout($seconds)
                ->post('https://generativelanguage.googleapis.com/v1beta/models/'.$model.':generateContent', [
                    'systemInstruction' => ['parts' => [['text' => $instructions."\nReturn exactly one function call at a time. Never emit parallel calls or a final text answer."]]],
                    'contents' => $contents,
                    'tools' => [['functionDeclarations' => $declarations]],
                    'toolConfig' => ['functionCallingConfig' => ['mode' => 'ANY']],
                    'generationConfig' => [
                        'candidateCount' => 1,
                        'maxOutputTokens' => AgentLimits::outputTokens(),
                        'thinkingConfig' => ['thinkingLevel' => strtoupper(AgentLimits::effort())],
                    ],
                ]);
        } catch (ConnectionException $error) {
            Log::warning('Commerce model connection failed', [
                'provider' => 'gemini', 'model' => $model, 'effort' => AgentLimits::effort(),
                'request_timeout_seconds' => $seconds,
                'duration_ms' => (int) ((hrtime(true) - $started) / 1_000_000),
            ]);
            throw new ChatbotException(ChatbotError::OpenAiTimeout, 'Gemini connection timed out.', true, $error);
        }
        UsageMetrics::record('gemini',$model,$response->status(),(int)((hrtime(true)-$started)/1_000_000),$response->json('usageMetadata.promptTokenCount'),$response->json('usageMetadata.candidatesTokenCount'));
        Log::info('Commerce model call', [
            'provider' => 'gemini', 'model' => $model, 'effort' => AgentLimits::effort(),
            'http_status' => $response->status(), 'request_timeout_seconds' => $seconds,
            'duration_ms' => (int) ((hrtime(true) - $started) / 1_000_000),
            'input_tokens' => $response->json('usageMetadata.promptTokenCount'),
            'output_tokens' => $response->json('usageMetadata.candidatesTokenCount'),
            'reasoning_tokens' => $response->json('usageMetadata.thoughtsTokenCount'),
        ]);
        if ($response->status() === 429) {
            throw new ChatbotException(ChatbotError::OpenAiRateLimited, 'Gemini rate limited.', true);
        }
        if ($response->serverError() || $response->status() === 408) {
            throw new ChatbotException(ChatbotError::OpenAiProviderError, 'Gemini temporarily unavailable.', true);
        }
        if (! $response->successful()) {
            throw new ChatbotException(ChatbotError::OpenAiProviderError, 'Gemini request failed.');
        }

        // Decode objects without flattening empty argument objects to JSON arrays.
        // Retain the entire native content, including all thoughtSignature metadata.
        $body = json_decode($response->body());
        $candidate = $body->candidates[0] ?? null;
        $content = $candidate->content ?? null;
        if (($candidate->finishReason ?? null) !== 'STOP' || ($content->role ?? null) !== 'model'
            || ! is_array($content->parts ?? null)) {
            throw new ChatbotException(ChatbotError::PlannerInvalidOutput, 'Gemini did not complete a tool call.');
        }
        $calls = array_values(array_filter($content->parts, static fn ($part) => isset($part->functionCall)));
        if (count($calls) !== 1) {
            // Never execute a partial batch or select a side-effecting action from a parallel response.
            throw new ChatbotException(ChatbotError::PlannerInvalidOutput, 'Gemini must return exactly one tool call.');
        }
        $native = $calls[0]->functionCall;
        if (! is_string($native->name ?? null) || (isset($native->args) && ! $native->args instanceof stdClass)) {
            throw new ChatbotException(ChatbotError::PlannerInvalidOutput, 'Invalid Gemini tool arguments.');
        }
        $call = [
            'type' => 'function_call', 'call_id' => 'gemini_'.count($contents),
            'name' => $native->name, 'arguments' => json_encode($native->args ?? new stdClass, JSON_THROW_ON_ERROR),
            'gemini_content' => $content,
        ];

        return [[$call], $call];
    }

    /** Translate only the transport envelope; preserve native model parts verbatim. */
    private function contents(array $input): array
    {
        $contents = [];
        $pending = null;
        foreach ($input as $entry) {
            if (($entry['role'] ?? null) === 'user' && $pending === null) {
                $parts = [];
                foreach ($entry['content'] as $part) {
                    $parts[] = match ($part['type'] ?? null) {
                        'input_text' => ['text' => $part['text']],
                        'input_image' => $this->inline($part['image_url']),
                        'input_file' => $this->inline($part['file_data']),
                        default => throw new InvalidArgumentException('Unsupported Gemini input part.'),
                    };
                }
                $contents[] = ['role' => 'user', 'parts' => $parts];
            } elseif (($entry['type'] ?? null) === 'function_call' && $pending === null
                && isset($entry['gemini_content'])) {
                $native = $entry['gemini_content'];
                $contents[] = $native;
                $pending = $entry;
            } elseif (($entry['type'] ?? null) === 'function_call_output' && $pending !== null
                && ($entry['call_id'] ?? null) === $pending['call_id']) {
                $result = json_decode($entry['output'], false, 32, JSON_THROW_ON_ERROR);
                $functionResponse = ['name' => $pending['name'], 'response' => $result instanceof stdClass ? $result : ['result' => $result]];
                foreach ($pending['gemini_content']->parts as $part) {
                    if (isset($part->functionCall->id)) {
                        $functionResponse['id'] = $part->functionCall->id;
                    }
                }
                $contents[] = ['role' => 'user', 'parts' => [['functionResponse' => $functionResponse]]];
                $pending = null;
            } else {
                throw new InvalidArgumentException('Invalid Gemini conversation replay.');
            }
        }
        if ($pending !== null || $contents === []) {
            throw new InvalidArgumentException('Incomplete Gemini conversation replay.');
        }

        return $contents;
    }

    private function inline(string $data): array
    {
        [$header, $encoded] = array_pad(explode(',', $data, 2), 2, '');
        if (! str_starts_with($header, 'data:') || ! str_ends_with($header, ';base64') || $encoded === '') {
            throw new InvalidArgumentException('Invalid Gemini inline media.');
        }
        $mime = substr($header, 5, -7);
        if (! in_array($mime, ['image/jpeg', 'image/png', 'image/webp', 'image/gif', 'application/pdf'], true)) {
            throw new InvalidArgumentException('Unsupported Gemini media type.');
        }

        return ['inlineData' => ['mimeType' => $mime, 'data' => $encoded]];
    }
}
