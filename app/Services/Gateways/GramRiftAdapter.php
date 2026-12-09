<?php
namespace App\Services\Gateways;

use App\Models\ChatMessage;

final class GramRiftAdapter extends EnvelopeAdapter implements PhotoSender
{
    public function normalize(array $event,array $s): ?InboundMessage
    {
        if (!($p=$this->envelope($event))) return null;
        foreach ([$event['device_id'],$p['chat_id'],$p['from']] as $id) if (!preg_match('/\A[0-9]{1,191}\z/D',$id)) return null;
        $target=$this->identifier($p['thread_id']??$p['chat_id'],'thread_id');
        if (!preg_match('/\A[0-9]{1,191}\z/D',$target)) return null;
        // session_id is always "default" on normal GramRift events, not a profile ID.
        return new InboundMessage($event['device_id'],$s['profile']??'default',$p['chat_id'],$target,$p['from'],$p['id'],trim($p['body']), $this->quoteId($p));
    }
    public function sendPhoto(ChatMessage $m,array $s,array $image,string $caption): string
    {
        if(!GatewayCapabilities::allows($s,'send_image'))throw new \RuntimeException('Photo capability disabled.');
        $request=$this->request($s);
        if(($s['profile']??'default')!=='default')$request=$request->withHeaders(['X-GramRift-Profile'=>$s['profile']]);
        $ext=['image/jpeg'=>'jpg','image/png'=>'png','image/webp'=>'webp'][$image['mime_type']];
        $r=$request->attach('file',$image['bytes'],'catalog.'.$ext,['Content-Type'=>$image['mime_type']])->post($this->endpoint($s,'/send/media'),['thread_fbid'=>$m->chat]);
        return $this->confirmed($r,'message_id');
    }
    public function sendText(ChatMessage $m,array $s): string
    {
        $request=$this->request($s);
        if (($s['profile']??'default')!=='default') $request=$request->withHeaders(['X-GramRift-Profile'=>$s['profile']]);
        $response=$request->post($this->endpoint($s,'/send/message'),[
            'chat_id'=>$m->target??$m->chat,'message'=>mb_strcut($m->answer,0,10000,'UTF-8'),
            // Message and item IDs are not interchangeable; only quote known GraphQL IDs.
            'reply_to_message_id'=>str_starts_with($m->remote_id,'mid.')?$m->remote_id:'',
        ]);
        return $this->confirmed($response,'message_id');
    }
}
