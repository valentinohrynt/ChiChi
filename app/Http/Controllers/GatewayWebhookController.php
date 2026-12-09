<?php
namespace App\Http\Controllers;

use App\Jobs\ProcessMessage;
use App\Models\ChatMessage;
use App\Services\Gateways\{GatewayRegistry,GatewayCapabilities};
use Illuminate\Database\UniqueConstraintViolationException;
use Illuminate\Http\Request;
use Illuminate\Http\JsonResponse;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\RateLimiter;

final class GatewayWebhookController
{
    public function __invoke(Request $request,string $gateway,GatewayRegistry $registry): JsonResponse
    {
        try {$s=$registry->get($gateway);} catch(\InvalidArgumentException $e) {return response()->json(['error'=>'Gateway configuration invalid'],503);}
        if (!$s) return response()->json(['error'=>'Gateway not configured'],404);
        $raw=$request->getContent();
        if (strlen($raw)>65536) return response()->json(['error'=>'Payload too large'],413);
        $signature=$request->header('X-Hub-Signature-256','');
        if(!is_string($signature)||!hash_equals('sha256='.hash_hmac('sha256',$raw,$s['secret']),$signature)) return response()->json(['error'=>'Invalid signature'],401);
        try {$event=json_decode($raw,true,32,JSON_THROW_ON_ERROR|JSON_BIGINT_AS_STRING);} catch(\JsonException $e){return response()->json(['error'=>'Invalid JSON'],400);}
        if(!is_array($event)) return response()->json(['error'=>'Invalid envelope'],400);
        if (($event['event']??null)==='webhook.test') return response()->json(['status'=>'verified']);
        if (!config('chichi.enabled')) return response()->json(['status'=>'disabled']);
        if(in_array($event['event']??null,['message.edited','message.deleted','message.revoked'],true)){
            $state=app(\App\Services\Gateways\MessageLifecycle::class)->observe($gateway,$s,$event,$registry);
            return response()->json(['status'=>$state],$state==='busy'?503:200);
        }
        if(in_array($event['event']??null,['message.ack','message.read'],true)){
            $ok=app(\App\Services\Gateways\ReceiptObserver::class)->observe($gateway,$s,$event,$registry);
            return response()->json(['status'=>$ok?'observed':'ignored']);
        }
        if(($event['event']??null)==='comment'){
            $state=app(\App\Services\Gateways\SocialOperations::class)->ingest($gateway,$s,$event,$registry);
            return response()->json(['status'=>$state],match($state){'account_mismatch'=>403,'invalid'=>422,default=>200});
        }
        $m=$registry->adapter($s)->normalize($event,$s);
        if (!$m) return response()->json(['status'=>'ignored']);
        if(!GatewayCapabilities::allows($s,$m->mediaType===null?'receive_text':match($m->mediaType){'image'=>'receive_image','audio'=>'receive_audio','video'=>'receive_video',default=>'receive_pdf'}))return response()->json(['status'=>'ignored']);
        if (isset($s['account']) && $s['account']!==$m->account) return response()->json(['error'=>'Account mismatch'],403);
        $aliases=[$m->sender];
        if ($s['type']==='gowa'&&str_ends_with($m->sender,'@s.whatsapp.net')) $aliases[]=strstr($m->sender,'@',true);
        $blocked=$s['blocked']??config('chichi.blocked');
        $allowed=$s['allowed']??config('chichi.allowed');
        if(!is_array($blocked)||!is_array($allowed)) return response()->json(['error'=>'Invalid access policy'],503);
        if (array_intersect($aliases,$blocked)||(($s['allow_all']??config('chichi.allow_all'))!==true&&!array_intersect($aliases,$allowed))) return response()->json(['status'=>'ignored']);
        if (config('queue.default')!=='database'||(config('queue.connections.database.connection')&&config('queue.connections.database.connection')!==config('database.default'))||config('queue.connections.database.after_commit')) return response()->json(['error'=>'Database queue required'],503);
        $legacy=($s['legacy']??false)&&$gateway==='gowa';
        $scope=hash('sha256',json_encode($legacy?[$m->device,$m->chat]:[$gateway,$m->account,$m->chat,$m->sender],JSON_THROW_ON_ERROR));
        $key=hash('sha256',json_encode($legacy?[$m->account,$m->chat,$m->messageId]:[$gateway,$m->account,$m->chat,$m->messageId],JSON_THROW_ON_ERROR));
        if(ChatMessage::where('event_key',$key)->exists()) return response()->json(['status'=>'duplicate']);
        if(!RateLimiter::attempt('chichi:'.$scope,20,fn()=>true,60)) return response()->json(['error'=>'Rate limited'],429);
        try {
            DB::transaction(function() use($m,$key,$scope,$gateway,$registry,$s){
                $row=ChatMessage::create(['event_key'=>$key,'scope'=>$scope,'gateway_id'=>$gateway,'account_id'=>$m->account,'route_fingerprint'=>$registry->fingerprint($s),'device'=>$m->device,'chat'=>$m->chat,'target'=>$m->target,'remote_id'=>$m->messageId,'question'=>$m->text,'sender_id'=>$m->sender,'quoted_id'=>$m->quotedId,'media_type'=>$m->mediaType,'attachment_id'=>$m->attachmentId,'status'=>'pending']);
                ProcessMessage::dispatch($row->id)->onQueue('chatbot')->delay(now()->addSeconds($m->quotedId===null && $m->mediaType===null && \App\Services\Commerce\BusinessRequests::command($m->text)===null ? min(5,max(0,(int)config('chichi.debounce_seconds',2))) : 0))->beforeCommit();
            });
        } catch(UniqueConstraintViolationException $e){
            if(!ChatMessage::where('event_key',$key)->exists()) throw $e;
            return response()->json(['status'=>'duplicate']);
        }
        return response()->json(['status'=>'queued'],202);
    }
}
