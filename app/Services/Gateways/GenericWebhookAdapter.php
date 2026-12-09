<?php
namespace App\Services\Gateways;

use App\Models\ChatMessage;

final class GenericWebhookAdapter extends EnvelopeAdapter implements PhotoSender, InboundMediaReader, AttachmentReader
{
    public function normalize(array $event,array $s): ?InboundMessage
    {
        if (!($p=$this->envelope($event,($s['inbound_media']??false)===true && isset($s['media_download_path'])))) return null;
        return new InboundMessage($event['device_id'],$this->identifier($event['session_id']??$event['device_id'],'session_id'),$p['chat_id'],$p['chat_id'],$p['from'],$p['id'],trim($p['body']), $this->quoteId($p),!empty($p['image'])?'image':(!empty($p['document'])?'document':null));
    }
    public function media(ChatMessage $m,array $s): ?array
    {
        return InboundAttachment::model($this->attachment($m,$s),(string)$m->media_type);
    }
    public function attachment(ChatMessage $m,array $s): ?array
    {
        if(($s['inbound_media']??false)!==true||!isset($s['media_download_path'])||!in_array($m->media_type,['image','document'],true))return null;
        $tmp=tempnam(sys_get_temp_dir(),'chichi-generic-');
        if($tmp===false)return null;
        try{
            $response=$this->request($s)->withOptions(\App\Services\Chatbot\MediaDownloadLimits::options($tmp,5*1024*1024))->post($this->endpoint($s,$s['media_download_path']),['account_id'=>$m->account_id,'chat_id'=>$m->chat,'message_id'=>$m->remote_id]);
            $size=filesize($tmp);
            if(!$response->successful()||$size===false||$size<1||$size>5*1024*1024)return null;
            $bytes=file_get_contents($tmp);

            if(!is_string($bytes))return null;
            return InboundAttachment::validate($bytes,(string)$m->media_type);
        }catch(\Throwable $e){return null;}finally{@unlink($tmp);}
    }
    public function sendPhoto(ChatMessage $m,array $s,array $image,string $caption): string
    {
        if(!GatewayCapabilities::allows($s,'send_image')||!isset($s['photo_send_path']))throw new \RuntimeException('Photo capability not configured.');
        $ext=['image/jpeg'=>'jpg','image/png'=>'png','image/webp'=>'webp'][$image['mime_type']];
        $r=$this->request($s)->attach('file',$image['bytes'],'catalog.'.$ext,['Content-Type'=>$image['mime_type']])->post($this->endpoint($s,$s['photo_send_path']),['account_id'=>$m->account_id,'chat_id'=>$m->target??$m->chat,'caption'=>$caption,'reply_to'=>$m->remote_id]);
        return $this->confirmed($r,$s['id_path'],$s['status_path']??null,$s['status_value']??null);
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
