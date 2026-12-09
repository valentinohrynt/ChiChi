<?php

namespace App\Services\Chatbot;

use RuntimeException;
use Throwable;

class ChatbotException extends RuntimeException
{
    public function __construct(
        public readonly ChatbotError $category,
        string $message,
        public readonly bool $retryable = false,
        ?Throwable $previous = null,
    ) {
        parent::__construct($message, 0, $previous);
    }
}
