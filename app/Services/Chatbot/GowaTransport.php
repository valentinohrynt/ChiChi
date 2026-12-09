<?php

namespace App\Services\Chatbot;

use Illuminate\Http\Client\PendingRequest;
use Illuminate\Support\Facades\Http;

final class GowaTransport
{
    public function endpoint(string $path): string
    {
        return rtrim((string) config('chatbot.gowa.url'), '/').'/'.ltrim($path, '/');
    }

    public function request(?string $deviceId = null): PendingRequest
    {
        $request = Http::acceptJson()->connectTimeout(5)->timeout(15)->withOptions(['allow_redirects' => false]);
        if (config('chatbot.gowa.username') !== '') {
            $request = $request->withBasicAuth(config('chatbot.gowa.username'), config('chatbot.gowa.password'));
        }

        return $deviceId === null ? $request : $request->withHeaders(['X-Device-Id' => $deviceId]);
    }
}
