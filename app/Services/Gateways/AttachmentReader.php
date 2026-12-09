<?php
namespace App\Services\Gateways;
use App\Models\ChatMessage;
interface AttachmentReader
{
    public function attachment(ChatMessage $m,array $s): ?array;
}
