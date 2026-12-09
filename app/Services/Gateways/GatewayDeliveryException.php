<?php
namespace App\Services\Gateways;

use App\Services\Chatbot\DeliveryFailure;
use RuntimeException;

final class GatewayDeliveryException extends RuntimeException
{
    public function __construct(public readonly DeliveryFailure $failure)
    {
        parent::__construct('Gateway delivery could not be confirmed.');
    }
}
