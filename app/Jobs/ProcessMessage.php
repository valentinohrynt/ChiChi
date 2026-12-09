<?php
namespace App\Jobs;

use App\Models\ChatMessage;
use App\Services\Commerce\ConversationAgent;
use App\Services\Chatbot\GowaDeliveryException;
use App\Services\Gateways\GatewayRegistry;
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
            if(ChatMessage::where('scope',$message->scope)->where('id','<',$message->id)->whereIn('status',['pending','ready'])->exists()) {$this->release(15);return;}
            try {$settings=$gateways->get($message->gateway_id);} catch(\InvalidArgumentException $e) {$settings=null;}
            if(!$settings || (isset($settings['account']) && $settings['account']!==$message->account_id)
                || ($message->route_fingerprint!==null && !hash_equals($message->route_fingerprint,$gateways->fingerprint($settings)))
                || ($message->route_fingerprint===null && !($settings['legacy']??false))) {
                $message->update(['status'=>'gateway_unavailable']);return;
            }
            if($message->status==='pending'){
                $history=ChatMessage::where('scope',$message->scope)->where('id','<',$message->id)->where('status','sent')->where('created_at','>=',now()->subHours(2))->latest('id')->limit(10)->get()->reverse()->values()->map(fn($m)=>['customer'=>$m->question,'assistant'=>$m->answer])->all();
                try {$answer=$agent->run($message->question,$history);} catch(Throwable $e) {
                    Log::warning('ChiChi generation failed',['message_id'=>$message->id,'exception'=>get_class($e)]);
                    if($this->attempts()<3){$this->release(15);return;}
                    $answer='Maaf, layanan sedang mengalami kendala. Silakan coba lagi nanti. / Sorry, the service is temporarily unavailable.';
                }
                $message->update(['answer'=>mb_substr($answer,0,12000),'status'=>'ready']);
            }
            // Persist before remote send. An ambiguous result is never retried automatically.
            $message->update(['status'=>'sending']);
            try {
                $id=$gateways->adapter($settings)->sendText($message,$settings);
                $message->update(['outgoing_id'=>$id,'status'=>'sent']);
            } catch(GowaDeliveryException $e) {
                $message->update(['status'=>'delivery_'.$e->failure->value]);
            } catch(Throwable $e) {
                $message->update(['status'=>'delivery_unknown']);
            }
        } finally {$lock->release();}
    }

    public function failed(?Throwable $exception): void
    {
        ChatMessage::whereKey($this->messageId)->whereIn('status',['pending','ready'])->update(['status'=>'failed']);
    }
}
