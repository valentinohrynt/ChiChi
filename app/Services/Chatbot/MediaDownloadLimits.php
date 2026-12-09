<?php

namespace App\Services\Chatbot;

use InvalidArgumentException;
use Psr\Http\Message\ResponseInterface;

final class MediaDownloadLimits
{
    public static function options(mixed $sink, int $maximumBytes): array
    {
        return [
            'allow_redirects' => false, 'decode_content' => false, 'sink' => $sink,
            'on_headers' => static function (ResponseInterface $response) use ($maximumBytes): void {
                if ((int) $response->getHeaderLine('Content-Length') > $maximumBytes) {
                    throw new InvalidArgumentException('Media exceeds the download size limit.');
                }
            },
            'progress' => static function ($total, $downloaded) use ($maximumBytes): void {
                if ($total > $maximumBytes || $downloaded > $maximumBytes) {
                    throw new InvalidArgumentException('Media exceeds the download size limit.');
                }
            },
        ];
    }
}
