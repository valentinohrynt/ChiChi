<?php
namespace App\Services\Gateways;

final readonly class InboundMessage
{
    public function __construct(
        public string $account,
        public string $device,
        public string $chat,
        public string $target,
        public string $sender,
        public string $messageId,
        public string $text,
        public ?string $quotedId = null,
        public ?string $mediaType = null,
        public ?string $attachmentId = null,
    ) {}
}
