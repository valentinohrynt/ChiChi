<?php
namespace App\Services\Gateways;

use App\Models\ChatMessage;

final class GenericWebhookAdapter extends EnvelopeAdapter
{
    public function normalize(array $event,array $s): ?InboundMessage
    {
        if (!($p=$this->envelope($event))) return null;
        return new InboundMessage($event['device_id'],$this->identifier($event['session_id']??$event['device_id'],'session_id'),$p['chat_id'],$p['chat_id'],$p['from'],$p['id'],trim($p['body']), $this->quoteId($p));
    }
    public function sendText(ChatMessage $m,array $s): string
    {
        $map=$s['fields']??[];
        $payload=[
            ($map['chat']??'chat_id')=>$m->target??$m->chat,
            ($map['text']??'message')=>$m->answer,
        ];
        if(isset($map['reply'])) $payload[$map['reply']]=$m->remote_id;
        if(isset($map['account'])) $payload[$map['account']]=$m->account_id;
        if(isset($map['device'])) $payload[$map['device']]=$m->device;
        $response=$this->request($s)->post($this->endpoint($s,$s['send_path']),$payload);
        return $this->confirmed($response,$s['id_path'],$s['status_path']??null,$s['status_value']??null);
    }
}
