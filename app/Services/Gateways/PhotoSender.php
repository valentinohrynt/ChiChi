<?php
namespace App\Services\Gateways;
use App\Models\ChatMessage;
interface PhotoSender
{
    public function sendPhoto(ChatMessage $m,array $s,array $image,string $caption): string;
}
