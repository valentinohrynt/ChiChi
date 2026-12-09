<?php
namespace App\Services\Gateways;

use App\Models\ChatMessage;

interface GatewayAdapter
{
    public function normalize(array $event, array $settings): ?InboundMessage;
    public function sendText(ChatMessage $message, array $settings): string;
}
