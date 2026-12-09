<?php
namespace App\Services\Gateways;
use App\Models\ChatMessage;
interface InboundMediaReader
{
    public function media(ChatMessage $m,array $s): ?array;
}
