<?php
namespace App\Services\Gateways;

use App\Models\ChatMessage;

final class GowaAdapter extends EnvelopeAdapter implements PhotoSender, InboundMediaReader, OperatorMediaSender
{
    public function normalize(array $event,array $s): ?InboundMessage
    {
        if (!($p=$this->envelope($event,GatewayCapabilities::allows($s,'receive_image'),GatewayCapabilities::allows($s,'receive_audio')))) return null;
        $jid=$p['chat_id'];
        if (!preg_match('/\A[0-9]+@(s\.whatsapp\.net|lid)\z/D',$jid)||$p['from']!==$jid) return null;
        $account=$event['device_id'];
        $device=$this->identifier($s['device']??($event['session_id']??$account),'session_id');
        return new InboundMessage($account,$device,$jid,$jid,$p['from'],$p['id'],trim($p['body']), $this->quoteId($p),!empty($p['image'])?'image':(!empty($p['document'])?'document':(!empty($p['audio'])?'audio':null)));
    }
    public function media(ChatMessage $m,array $s): ?array
    {
        if (!GatewayCapabilities::allows($s,match($m->media_type){'image'=>'receive_image','document'=>'receive_pdf','audio'=>'receive_audio',default=>'unsupported'})) return null;
        $request=fn()=>$this->request($s)->withHeaders(['X-Device-Id'=>$m->device]);
        $metadata=$request()->get($this->endpoint($s,'/message/'.rawurlencode($m->remote_id).'/download'),['phone'=>$m->chat]);
        if (!$metadata->successful()||$metadata->json('code')!=='SUCCESS') return null;
        $url=$metadata->json('results.file_url');
        $path=is_string($url)?parse_url($url,PHP_URL_PATH):null;
        $decoded=is_string($path)?rawurldecode($path):'';
        if (!str_starts_with($decoded,'/statics/media/')||str_contains($decoded,'\\')||preg_match('~(?:^|/)\.\.?(/|$)~',$decoded)||preg_match('/[\x00-\x20?#]/',$decoded)) return null;
        $limit=5*1024*1024;
        if ((int)$metadata->json('results.file_size')>$limit) return null;
        $tmp=tempnam(sys_get_temp_dir(),'chichi-media-');
        if($tmp===false)return null;
        try{
            $response=$request()->withOptions(\App\Services\Chatbot\MediaDownloadLimits::options($tmp,$limit))->get($this->endpoint($s,$path));
            $size=filesize($tmp);
            if(!$response->successful()||$size===false||$size<1||$size>$limit)return null;
            $bytes=file_get_contents($tmp);
            if(!is_string($bytes))return null;
            if($m->media_type==='audio')return app(\App\Services\Commerce\AudioTranscriber::class)->transcribe($bytes);
            $mime=(new \finfo(FILEINFO_MIME_TYPE))->buffer($bytes);
            if($m->media_type==='image'){
                $img=@getimagesizefromstring($bytes);
                if(!$img||$img[0]*$img[1]>25000000||$mime!==($img['mime']??null)||!in_array($mime,['image/jpeg','image/png','image/webp'],true))return null;
            }elseif($mime!=='application/pdf'||!str_starts_with($bytes,'%PDF-'))return null;
            $data='data:'.$mime.';base64,'.base64_encode($bytes);
            return $mime==='application/pdf'?['type'=>'input_file','filename'=>'customer-document.pdf','file_data'=>$data]:['type'=>'input_image','image_url'=>$data];
        }catch(\Throwable $e){return null;}finally{@unlink($tmp);}
    }

    public function operatorAction(ChatMessage $m,array $s,string $action,?string $value): bool
    {
        $feature=match($action){'read'=>'mark_read','reaction'=>'reaction','typing'=>'typing',default=>'unsupported'};
        if(!GatewayCapabilities::allows($s,$feature))return false;
        $path=match($action){'read'=>'/message/'.rawurlencode($m->remote_id).'/read','reaction'=>'/message/'.rawurlencode($m->remote_id).'/reaction','typing'=>'/send/chat-presence'};
        $body=['phone'=>$m->chat];
        if($action==='reaction')$body['emoji']=$value;
        if($action==='typing')$body['action']=$value;
        $r=$this->request($s)->withHeaders(['X-Device-Id'=>$m->device])->post($this->endpoint($s,$path),$body);
        return $r->status()===200&&$r->json('code')==='SUCCESS';
    }
    public function sendOperatorMedia(ChatMessage $m,array $s,array $media): string
    {
        $kind=$media['kind'];
        if(!in_array($kind,['image','audio','video'],true)||!GatewayCapabilities::allows($s,$kind==='image'?'operator_image':'send_'.$kind))throw new \RuntimeException('Media capability disabled.');
        $body=['phone'=>$m->target??$m->chat,'reply_message_id'=>$m->remote_id];
        if($kind==='audio')$body['ptt']='false';
        if($kind==='video'){$body['hd']='false';$body['compress']='false';}
        $r=$this->request($s)->timeout(35)->withHeaders(['X-Device-Id'=>$m->device])->attach($kind,$media['bytes'],$media['filename'],['Content-Type'=>$media['mime']])->post($this->endpoint($s,'/send/'.$kind),$body);
        return $this->confirmed($r,'results.message_id','code','SUCCESS');
    }
    public function sendPhoto(ChatMessage $m,array $s,array $image,string $caption): string
    {
        if(!GatewayCapabilities::allows($s,'send_image'))throw new \RuntimeException('Photo capability disabled.');
        $ext=['image/jpeg'=>'jpg','image/png'=>'png','image/webp'=>'webp'][$image['mime_type']];
        $r=$this->request($s)->withHeaders(['X-Device-Id'=>$m->device])->attach('image',$image['bytes'],'catalog.'.$ext,['Content-Type'=>$image['mime_type']])->post($this->endpoint($s,'/send/image'),[
            'phone'=>$m->target??$m->chat,'caption'=>$caption,'reply_message_id'=>$m->remote_id,
        ]);
        return $this->confirmed($r,'results.message_id','code','SUCCESS');
    }
    public function sendText(ChatMessage $m,array $s): string
    {
        $response=$this->request($s)->withHeaders(['X-Device-Id'=>$m->device])->post($this->endpoint($s,'/send/message'),[
            'phone'=>$m->target??$m->chat,'message'=>$m->answer,'reply_message_id'=>$m->remote_id,
        ]);
        return $this->confirmed($response,'results.message_id','code','SUCCESS');
    }
}
