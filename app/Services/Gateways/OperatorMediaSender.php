<?php
namespace App\Services\Gateways;
use App\Models\ChatMessage;
interface OperatorMediaSender
{
    public function sendOperatorMedia(ChatMessage $m,array $s,array $media): string;
}
