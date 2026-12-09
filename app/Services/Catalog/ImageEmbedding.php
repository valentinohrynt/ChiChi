<?php

namespace App\Services\Catalog;

use Illuminate\Http\Client\ConnectionException;
use Illuminate\Http\Client\RequestException;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Log;
use RuntimeException;

final class ImageEmbedding
{
    private const DIMENSION = 1024;

    public function __construct(private ?string $modelOverride = null, private ?string $revisionOverride = null) {}

    public function dimension(): int
    {
        return self::DIMENSION;
    }

    public function version(): string
    {
        return hash('sha256', $this->model().'|'.($this->revisionOverride ?? config('catalog.vector.revision'))
            .'|'.self::DIMENSION.'|'.config('catalog.vector.collection'));
    }

    public function embed(array $image, bool $query, bool $retry = true): array
    {
        $mime = $image['mime_type'];
        $size = @getimagesizefromstring($image['bytes']);
        if (! in_array($mime, ['image/jpeg', 'image/png', 'image/webp'], true)
            || ($size['mime'] ?? null) !== $mime || $size[0] * $size[1] > 16_000_000) {
            throw new RuntimeException('Image format or size is unsupported for embeddings.');
        }

        return $this->request([['type' => 'image_base64', 'image_base64' => 'data:'.$mime.';base64,'.base64_encode($image['bytes'])]], $query, 'image', $retry);
    }

    public function embedText(string $text,bool $query=true): array
    {
        $text = trim($text);
        if ($text === '' || mb_strlen($text) > 1000) {
            throw new RuntimeException('Visual text query is empty or too long.');
        }

        return $this->request([['type' => 'text', 'text' => $text]], $query, 'text');
    }

    private function request(array $content, bool $query, string $modality, bool $retry = true): array
    {
        $key = config('catalog.vector.voyage_key');
        if (! is_string($key) || trim($key) === '') {
            throw new RuntimeException('Voyage API configuration is missing.');
        }
        $started = hrtime(true);
        $response = Http::withToken($key)->acceptJson()->withoutRedirecting()->connectTimeout(3)->timeout($query ? 8 : 30)
            ->retry($retry && !$query ? 2 : 1, 200, static fn ($exception) => $exception instanceof ConnectionException
                || ($exception instanceof RequestException && $exception->response->serverError()), throw: false)
            ->post('https://api.voyageai.com/v1/multimodalembeddings', [
                'model' => $this->model(), 'input_type' => $query ? 'query' : 'document',
                'truncation' => false, 'inputs' => [['content' => $content]],
            ]);
        if (! $response->successful()) {
            throw new RuntimeException('Voyage embedding request failed with HTTP '.$response->status().'.');
        }
        $vector = $response->json('data.0.embedding');
        if (! is_array($vector) || ! array_is_list($vector) || count($vector) !== self::DIMENSION
            || array_filter($vector, static fn ($value) => (! is_float($value) && ! is_int($value)) || ! is_finite((float) $value)) !== []
            || array_sum(array_map(static fn ($value) => $value ** 2, $vector)) <= 0) {
            throw new RuntimeException('Voyage returned an invalid multimodal vector.');
        }
        Log::info('Multimodal embedding generated.', [
            'model' => $this->model(), 'input_type' => $query ? 'query' : 'document', 'modality' => $modality,
            'image_pixels' => $response->json('usage.image_pixels'),
            'total_tokens' => $response->json('usage.total_tokens'),
            'duration_ms' => (int) ((hrtime(true) - $started) / 1_000_000),
        ]);

        return $vector;
    }

    public function model(): string
    {
        return $this->modelOverride ?? (string) config('catalog.vector.model');
    }
}
