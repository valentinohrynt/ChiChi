<?php
namespace App\Jobs;

use App\Models\ChatMessage;
use App\Services\Commerce\ConversationAgent;
use App\Services\Chatbot\{GowaTransport,GowaResponseDecoder,GowaDeliveryException};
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

    public function handle(ConversationAgent $agent,GowaTransport $transport,GowaResponseDecoder $decoder): void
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
                $response=$transport->request($message->device)->post($transport->endpoint('/send/message'),['phone'=>$message->chat,'message'=>$message->answer,'reply_message_id'=>$message->remote_id]);
                $id=$decoder->confirmedId($response);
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
