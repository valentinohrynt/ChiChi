<?php
namespace App\Services\Gateways;

use App\Models\ChatMessage;

final class GowaAdapter extends EnvelopeAdapter
{
    public function normalize(array $event,array $s): ?InboundMessage
    {
        if (!($p=$this->envelope($event))) return null;
        $jid=$p['chat_id'];
        if (!preg_match('/\A[0-9]+@(s\.whatsapp\.net|lid)\z/D',$jid)||$p['from']!==$jid) return null;
        $account=$event['device_id'];
        $device=$this->identifier($s['device']??($event['session_id']??$account),'session_id');
        return new InboundMessage($account,$device,$jid,$jid,$p['from'],$p['id'],trim($p['body']));
    }
    public function sendText(ChatMessage $m,array $s): string
    {
        $response=$this->request($s)->withHeaders(['X-Device-Id'=>$m->device])->post($this->endpoint($s,'/send/message'),[
            'phone'=>$m->target??$m->chat,'message'=>$m->answer,'reply_message_id'=>$m->remote_id,
        ]);
        return $this->confirmed($response,'results.message_id','code','SUCCESS');
    }
}
