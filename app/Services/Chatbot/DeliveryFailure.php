<?php

namespace App\Services\Chatbot;

enum DeliveryFailure: string
{
    case Rejected = 'rejected';
    case Deferred = 'deferred';
    case Unknown = 'unknown';

    public function messageStatus(bool $hasConfirmedMessages): string
    {
        if ($hasConfirmedMessages) {
            return MessageStatus::PartialDelivery->value;
        }

        return match ($this) {
            self::Rejected => MessageStatus::Failed->value,
            self::Deferred => MessageStatus::DeliveryDeferred->value,
            self::Unknown => MessageStatus::DeliveryUnknown->value,
        };
    }

    public function errorCategory(bool $hasConfirmedMessages): ChatbotError
    {
        return $hasConfirmedMessages ? ChatbotError::PartialDelivery : match ($this) {
            self::Rejected => ChatbotError::DeliveryRejected,
            self::Deferred => ChatbotError::DeliveryDeferred,
            self::Unknown => ChatbotError::DeliveryUnknown,
        };
    }
}
