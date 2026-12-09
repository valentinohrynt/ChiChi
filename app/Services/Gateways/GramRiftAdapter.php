<?php
namespace App\Services\Gateways;

use App\Models\ChatMessage;

final class GramRiftAdapter extends EnvelopeAdapter implements PhotoSender, InboundMediaReader, OperatorMediaSender
{
    public function normalize(array $event,array $s): ?InboundMessage
    {
        // v2 media is account-scoped. Never use source_url or arbitrary download_url.
        $p=$event['payload']??null;$attachment=null;$kind=null;
        if(!is_array($p))return null;
        if(isset($event['profile_id'])&&$event['profile_id']!==($s['profile']??'default'))return null;
        if(($p['schema_version']??null)===2){
            if(in_array($p['type']??null,['ephemeral','unknown'],true)||($p['view_once']??false)===true)return null;
            $attachments=$p['attachments']??[];
            if(!is_array($attachments)||!array_is_list($attachments))return null;
            if($attachments!==[]){
                if(count($attachments)!==1||!is_array($attachments[0]))return null;
                $a=$attachments[0];$kind=$a['type']??null;$attachment=$a['id']??null;
                if(!in_array($kind,['image','audio'],true)||($p['type']??null)!==$kind||!is_string($attachment)||!preg_match('/\A[a-f0-9]{64}\z/D',$attachment)||($a['download_url']??null)!=='/media/'.$attachment||!GatewayCapabilities::allows($s,'receive_'.$kind))return null;
                unset($p['attachments']);$p[$kind]=true;$event['payload']=$p;
            }elseif(in_array($p['type']??null,['image','audio','video','gif','sticker'],true))return null;
        }
        if (!($p=$this->envelope($event,GatewayCapabilities::allows($s,'receive_image'),GatewayCapabilities::allows($s,'receive_audio')))) return null;
        if($attachment===null&&(!empty($p['image'])||!empty($p['audio'])||!empty($p['document'])))return null;
        foreach ([$event['device_id'],$p['chat_id'],$p['from']] as $id) if (!preg_match('/\A[0-9]{1,191}\z/D',$id)) return null;
        $target=$this->identifier($p['thread_id']??$p['chat_id'],'thread_id');
        if (!preg_match('/\A[0-9]{1,191}\z/D',$target)) return null;
        // session_id is always "default" on normal GramRift events, not a profile ID.
        return new InboundMessage($event['device_id'],$s['profile']??'default',$p['chat_id'],$target,$p['from'],$p['id'],trim($p['body']), $this->quoteId($p),$kind,$attachment);
    }
    public function media(ChatMessage $m,array $s): ?array
    {
        if(!in_array($m->media_type,['image','audio'],true)||!GatewayCapabilities::allows($s,'receive_'.$m->media_type)||!is_string($m->attachment_id)||!preg_match('/\A[a-f0-9]{64}\z/D',$m->attachment_id))return null;
        $tmp=tempnam(sys_get_temp_dir(),'chichi-ig-');if($tmp===false)return null;
        try{
            $request=$this->request($s);
            if(($s['profile']??'default')!=='default')$request=$request->withHeaders(['X-GramRift-Profile'=>$s['profile']]);
            $response=$request->withOptions(\App\Services\Chatbot\MediaDownloadLimits::options($tmp,5*1024*1024))->get($this->endpoint($s,'/media/'.$m->attachment_id));
            $size=filesize($tmp);
            if(!$response->successful()||$size===false||$size<1||$size>5*1024*1024)return null;
            $bytes=file_get_contents($tmp);if(!is_string($bytes))return null;
            if($m->media_type==='audio')return app(\App\Services\Commerce\AudioTranscriber::class)->transcribe($bytes);
            $mime=(new \finfo(FILEINFO_MIME_TYPE))->buffer($bytes);$img=@getimagesizefromstring($bytes);
            if(!$img||$img[0]*$img[1]>16000000||$mime!==($img['mime']??null)||!in_array($mime,['image/jpeg','image/png','image/webp'],true))return null;
            return ['type'=>'input_image','image_url'=>'data:'.$mime.';base64,'.base64_encode($bytes)];
        }catch(\Throwable $e){return null;}finally{@unlink($tmp);}
    }
    public function sendOperatorMedia(ChatMessage $m,array $s,array $media): string
    {
        $kind=$media['kind'];
        if(!in_array($kind,['image','audio','video'],true)||!GatewayCapabilities::allows($s,$kind==='image'?'operator_image':'send_'.$kind))throw new \RuntimeException('Media capability disabled.');
        $req=$this->request($s)->timeout(35);
        if(($s['profile']??'default')!=='default')$req=$req->withHeaders(['X-GramRift-Profile'=>$s['profile']]);
        $body=['thread_fbid'=>$m->chat,'voice'=>'false'];
        if(str_starts_with($m->remote_id,'mid.'))$body['reply_to_message_id']=$m->remote_id;
        $r=$req->attach('file',$media['bytes'],$media['filename'],['Content-Type'=>$media['mime']])->post($this->endpoint($s,'/send/media'),$body);
        return $this->confirmed($r,'message_id');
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
