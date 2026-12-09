<?php

namespace App\Services\Chatbot;

use Illuminate\Http\Client\Response;

final class GowaResponseDecoder
{
    public function confirmedId(Response $response, array $confirmedIds = [], string $part = 'text'): string
    {
        $candidate = $response->json('results.message_id');
        $id = is_string($candidate) && preg_match('/\A[a-z0-9_.:-]{1,191}\z/i', $candidate) ? $candidate : null;
        if ($response->successful() && $response->json('code') === 'SUCCESS' && $id !== null) {
            return $id;
        }
        $failure = match (true) {
            $response->status() === 429 => DeliveryFailure::Deferred,
            $id !== null => DeliveryFailure::Unknown,
            in_array($response->status(), [400, 401, 403, 404, 405, 413, 415, 422], true) => DeliveryFailure::Rejected,
            default => DeliveryFailure::Unknown,
        };
        $header = $response->header('Retry-After');
        $retryAfter = is_numeric($header) ? min(86400, max(0, (int) $header)) : null;

        throw new GowaDeliveryException($failure, $confirmedIds, httpStatus: $response->status(), unconfirmedId: $id, retryAfter: $retryAfter, part: $part);
    }
}
