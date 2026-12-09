<?php

namespace App\Services\Chatbot;

enum MessageStatus: string
{
    case Pending = 'pending';
    case Ready = 'ready';
    case Sending = 'sending';
    case Sent = 'sent';
    case Merged = 'merged';
    case Failed = 'failed';
    case DeliveryDeferred = 'delivery_deferred';
    case DeliveryUnknown = 'delivery_unknown';
    case PartialDelivery = 'partial_delivery';

    public function label(): string
    {
        return match ($this) {
            self::Pending => 'Menunggu', self::Ready => 'Siap dikirim', self::Sending => 'Sedang dikirim',
            self::Merged => 'Digabung ke pesan lain',
            self::Sent => 'Terkirim', self::Failed => 'Gagal', self::DeliveryDeferred => 'Tertunda',
            self::DeliveryUnknown => 'Belum terkonfirmasi', self::PartialDelivery => 'Terkirim sebagian',
        };
    }

    public static function terminalValues(): array
    {
        return array_column([self::Sent, self::Merged, self::Failed, self::DeliveryDeferred, self::DeliveryUnknown, self::PartialDelivery], 'value');
    }

    public static function unfinishedValues(): array
    {
        return array_column([self::Pending, self::Ready, self::Sending], 'value');
    }
}
