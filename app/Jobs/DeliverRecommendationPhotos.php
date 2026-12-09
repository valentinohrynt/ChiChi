<?php
namespace App\Jobs;
use App\Models\ChatMessage;
use App\Services\Gateways\GatewayRegistry;
use App\Services\Catalog\RecommendationPhotos;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\Cache;

final class DeliverRecommendationPhotos implements ShouldQueue
{
    use Queueable;
    public int $timeout=90;
    public int $tries=3;
    public function __construct(public int $messageId){}
    public function handle(GatewayRegistry $registry,RecommendationPhotos $photos): void
    {
        $m=ChatMessage::find($this->messageId);
        if(!$m||$m->status!=='sent'||$m->remote_change!==null||$m->outgoing_change!==null||$m->photo_status!==null||!config('chichi.enabled'))return;
        $lock=Cache::lock('chichi:conversation:'.$m->scope,200);
        if(!$lock->get()){$this->release(15);return;}
        try{
            $m->refresh();
            if($m->status!=='sent'||$m->remote_change!==null||$m->outgoing_change!==null||$m->photo_status!==null)return;
            $s=$registry->get($m->gateway_id);
            if(!$s||!$m->route_fingerprint||!hash_equals($m->route_fingerprint,$registry->fingerprint($s))||\Illuminate\Support\Facades\DB::table('conversation_controls')->where('scope',$m->scope)->where('paused',true)->exists()){$m->update(['photo_status'=>'skipped']);return;}
            // A newer customer message makes a delayed recommendation obsolete.
            if(ChatMessage::where('scope',$m->scope)->where('id','>',$m->id)->whereNotIn('status',['merged'])->exists()){$m->update(['photo_status'=>'skipped']);return;}
            if(!\App\Services\Gateways\GatewayCapabilities::allows($s,'send_image')){$m->update(['photo_status'=>'skipped']);return;}
            $photos->deliver($m,$registry,$s);
        }finally{$lock->release();}
    }
}
