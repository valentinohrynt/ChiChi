<?php

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;

class VerifyGowaSignature
{
    public function handle(Request $request, Closure $next): Response
    {
        $secret = config('chatbot.gowa.webhook_secret');
        if (! is_string($secret) || strlen($secret) < 32) {
            return response()->json(['error' => 'Webhook not configured.'], 503);
        }
        if (strlen($request->getContent()) > 65536) {
            return response()->json(['error' => 'Payload too large.'], 413);
        }
        $expected = 'sha256='.hash_hmac('sha256', $request->getContent(), $secret);
        if (! hash_equals($expected, $request->header('X-Hub-Signature-256', ''))) {
            return response()->json(['error' => 'Invalid signature.'], 401);
        }

        return $next($request);
    }
}
