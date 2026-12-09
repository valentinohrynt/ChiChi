<?php
namespace App\Http\Controllers;

use App\Jobs\ProcessMessage;
use App\Models\ChatMessage;
use Illuminate\Database\UniqueConstraintViolationException;
use Illuminate\Http\Request;
use Illuminate\Http\JsonResponse;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\RateLimiter;

class GowaWebhookController
{
    public function __invoke(Request $request): JsonResponse
    {
        if (!config('chichi.enabled') || $request->input('event') !== 'message' || $request->boolean('payload.is_from_me')) {
            return response()->json(['status'=>'ignored']);
        }
        $jid = $request->input('payload.chat_id');
        if (!is_string($jid) || !preg_match('/\A[0-9]+@(s\.whatsapp\.net|lid)\z/D',$jid)) {
            return response()->json(['status'=>'ignored']);
        }
        foreach (['image','document','audio','video','interactive_reply','selection'] as $field) {
            if ($request->input('payload.'.$field) !== null) return response()->json(['status'=>'unsupported']);
        }
        $data = $request->validate([
            'device_id'=>'required|string|max:191','session_id'=>'nullable|string|max:191',
            'payload.id'=>'required|string|max:191','payload.from'=>['required','string','regex:/\A[0-9]+@(s\.whatsapp\.net|lid)\z/D'],
            'payload.is_from_me'=>'required|boolean','payload.body'=>'required|string|max:2000',
        ]);
        $sender=$data['payload']['from'];
        if ($sender !== $jid) return response()->json(['status'=>'ignored']);
        $aliases=[$sender,str_ends_with($sender,'@s.whatsapp.net') ? strstr($sender,'@',true) : $sender];
        if (array_intersect($aliases,config('chichi.blocked')) || (!config('chichi.allow_all') && !array_intersect($aliases,config('chichi.allowed')))) return response()->json(['status'=>'ignored']);
        if (config('queue.default') !== 'database' || (config('queue.connections.database.connection') && config('queue.connections.database.connection') !== config('database.default')) || config('queue.connections.database.after_commit')) return response()->json(['error'=>'Database queue required'],503);
        $device=$data['session_id'] ?? (config('chatbot.gowa.device_id') ?: $data['device_id']);
        $scope=hash('sha256',json_encode([$device,$jid],JSON_THROW_ON_ERROR));
        $key=hash('sha256',json_encode([$data['device_id'],$jid,$data['payload']['id']],JSON_THROW_ON_ERROR));
        if (ChatMessage::where('event_key',$key)->exists()) return response()->json(['status'=>'duplicate']);
        if (!RateLimiter::attempt('chichi:'.$scope,20,fn()=>true,60)) return response()->json(['error'=>'Rate limited'],429);
        try {
            DB::transaction(function () use ($data,$jid,$device,$scope,$key) {
                $message=ChatMessage::create(['event_key'=>$key,'scope'=>$scope,'device'=>$device,'chat'=>$jid,'remote_id'=>$data['payload']['id'],'question'=>trim($data['payload']['body']),'status'=>'pending']);
                ProcessMessage::dispatch($message->id)->onQueue('chatbot')->beforeCommit();
            });
        } catch (UniqueConstraintViolationException $e) {
            if (!ChatMessage::where('event_key',$key)->exists()) throw $e;
            return response()->json(['status'=>'duplicate']);
        }
        return response()->json(['status'=>'queued'],202);
    }
}
