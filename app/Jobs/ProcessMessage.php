<?php
namespace App\Jobs;

use App\Models\ChatMessage;
use App\Services\Commerce\{ConversationAgent,ConversationContext,BusinessRequests};
use App\Services\Gateways\{GatewayRegistry,GatewayDeliveryException,GatewayCapabilities};
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\Log;
use Throwable;

class ProcessMessage implements ShouldQueue
{
    use Queueable;
    public int $timeout=150;
    public int $tries=10;
    public array $backoff=[10,30,60];

    public function __construct(public int $messageId) {}

    public function handle(ConversationAgent $agent,GatewayRegistry $gateways): void
    {
        $message=ChatMessage::find($this->messageId);
        if(!$message || !in_array($message->status,['pending','ready'],true)) return;
        if(!config('chichi.enabled')) {$message->update(['status'=>'disabled']);return;}
        $lock=Cache::lock('chichi:conversation:'.$message->scope,200);
        if(!$lock->get()) {$this->release(15);return;}
        try {
            $message->refresh();
            if(!in_array($message->status,['pending','ready'],true)) return;
            if($message->remote_change!==null){$message->update(['status'=>'remote_changed']);return;}
            if(ChatMessage::where('scope',$message->scope)->where('id','<',$message->id)->whereIn('status',['pending','ready'])->exists()) {$this->release(15);return;}
            try {$settings=$gateways->get($message->gateway_id);} catch(\InvalidArgumentException $e) {$settings=null;}
            if(!$settings || (isset($settings['account']) && $settings['account']!==$message->account_id)
                || ($message->route_fingerprint!==null && !hash_equals($message->route_fingerprint,$gateways->fingerprint($settings)))
                || ($message->route_fingerprint===null && !($settings['legacy']??false))) {
                $message->update(['status'=>'gateway_unavailable']);return;
            }
            if(!$message->manual_reply && \Illuminate\Support\Facades\DB::table('conversation_controls')->where('scope',$message->scope)->where('paused',true)->exists()){
                $message->update(['status'=>'human_pending','answer'=>null]);return;
            }
            if($message->status==='pending'&&$message->media_type==='video'){
                // Video is available to an operator, not an AI vision inference.
                $message->update(['status'=>'human_pending','answer'=>null]);return;
            }
            if($message->status==='pending'){
                $message->update(['photo_plan'=>null,'preference_snapshot'=>null]);
                $context=app(ConversationContext::class);
                $context->collect($message);
                $history=$context->history($message);
                try {
                    $adapter=$gateways->adapter($settings);
                    $media=$message->media_type==='audio'&&$message->transcript!==null&&GatewayCapabilities::allows($settings,'receive_audio') ? ['type'=>'transcript','text'=>$message->transcript] : ($message->media_type!==null && GatewayCapabilities::allows($settings,match($message->media_type){'image'=>'receive_image','audio'=>'receive_audio',default=>'receive_pdf'}) && $adapter instanceof \App\Services\Gateways\InboundMediaReader ? $adapter->media($message,$settings) : null);
                    $question=$message->buffered_question??$message->question;
                    $transcribed=false;
                    if(($media['type']??null)==='transcript'){
                        $transcribed=true;
                        $message->update(['transcript'=>$media['text']]);
                        $question.="\n[Transcribed customer voice note: ".$media['text']."]";
                        $media=null;
                    }
                    $command=$message->media_type===null?BusinessRequests::command($message->question):null;
                    $answer=$command!==null ? app(BusinessRequests::class)->apply($message,$command) : ($message->media_type!==null && $media===null && !$transcribed
                        ? 'Maaf, lampiran tidak dapat dibaca. Silakan kirim keterangan teks. / Sorry, the attachment could not be read. Please send a text description.'
                        : $agent->run($question,$history,$context->quoted($message),$media,$message));
                } catch(Throwable $e) {
                    Log::warning('ChiChi generation failed',['message_id'=>$message->id,'exception'=>get_class($e)]);
                    if($this->attempts()<3){$this->release(15);return;}
                    $answer='Maaf, layanan sedang mengalami kendala. Silakan coba lagi nanti. / Sorry, the service is temporarily unavailable.';
                }
                $message->update(['answer'=>mb_substr($answer,0,12000),'status'=>'ready']);
            }
            // Runtime gateway edits can occur during a model call. Recheck routing before send.
            try{$current=$gateways->get($message->gateway_id);}catch(\Throwable $e){$current=null;}
            if(!$current||!hash_equals($gateways->fingerprint($settings),$gateways->fingerprint($current))){
                $message->update(['status'=>'gateway_unavailable']);return;
            }
            $settings=$current;
            // Persist before remote send. An ambiguous result is never retried automatically.
            $message->update(['status'=>'sending']);
            try {
                $id=$gateways->adapter($settings)->sendText($message,$settings);
                $message->update(['outgoing_id'=>$id,'status'=>'sent']);
            } catch(GatewayDeliveryException $e) {
                $message->update(['status'=>'delivery_'.$e->failure->value]);
            } catch(Throwable $e) {
                $message->update(['status'=>'delivery_unknown']);
            }
            if($message->status==='sent'){
                try{app(\App\Services\Commerce\ConversationMemory::class)->remember($message);}catch(Throwable $e){Log::warning('Conversation memory update failed.');}
                if($message->photo_plan&&GatewayCapabilities::allows($settings,'send_image')) DeliverRecommendationPhotos::dispatch($message->id)->onQueue('chatbot');
            }
        } finally {$lock->release();}
    }

    public function failed(?Throwable $exception): void
    {
        ChatMessage::whereKey($this->messageId)->whereIn('status',['pending','ready'])->update(['status'=>'failed']);
    }
}
