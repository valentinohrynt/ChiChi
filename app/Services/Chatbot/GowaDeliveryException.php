<?php

namespace App\Services\Chatbot;

use RuntimeException;
use Throwable;

class GowaDeliveryException extends RuntimeException
{
    public function __construct(
        public readonly DeliveryFailure $failure,
        public readonly array $confirmedIds = [],
        string $message = 'GOWA delivery could not be confirmed.',
        ?Throwable $previous = null,
        public readonly ?int $httpStatus = null,
        public readonly ?string $unconfirmedId = null,
        public readonly ?int $retryAfter = null,
        public readonly string $part = 'text',
    ) {
        parent::__construct($message, 0, $previous);
    }
}
