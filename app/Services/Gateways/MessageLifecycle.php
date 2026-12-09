<?php
namespace App\Services\Gateways;
use App\Models\ChatMessage;
use Illuminate\Support\Facades\{Cache,DB};

final class MessageLifecycle
{
    public function observe(string $gateway,array $s,array $event,GatewayRegistry $reg): string
    {
        if(!GatewayCapabilities::allows($s,'observe_changes')||($event['device_id']??null)!==($s['account']??null))return 'ignored';
        $p=$event['payload']??null;$name=$event['event']??null;
        if(!is_array($p)||!in_array($name,['message.edited','message.deleted','message.revoked'],true))return 'ignored';
        $state=$name==='message.edited'?'edited':'deleted';$direction=null;
        if($s['type']==='gowa'){
            $chat=$p['chat_id']??null;
            $id=match($name){'message.edited'=>$p['original_message_id']??null,'message.deleted'=>$p['deleted_message_id']??null,'message.revoked'=>$p['revoked_message_id']??null};
            $direction=match($name){'message.edited'=>$p['is_from_me']??null,'message.deleted'=>$p['was_from_me']??null,'message.revoked'=>$p['revoked_from_me']??null};
            if(!is_bool($direction)||!is_string($chat)||!preg_match('/\A[0-9]+@(s\.whatsapp\.net|lid)\z/D',$chat))return 'ignored';
            if($name==='message.revoked'&&isset($p['revoked_chat'])&&$p['revoked_chat']!==$chat)return 'ignored';
        }elseif($s['type']==='gramrift'){
            if(isset($event['profile_id'])&&$event['profile_id']!==($s['profile']??'default'))return 'ignored';
            $chat=$p['thread_fbid']??null;$id=$p['message_id']??null;
            if(!is_string($chat)||!preg_match('/\A[0-9]{1,191}\z/D',$chat))return 'ignored';
        }else return 'ignored';
        if(!is_string($id)||!preg_match('/\A[!-~]{1,191}\z/D',$id))return 'ignored';
        $q=ChatMessage::where('gateway_id',$gateway)->where('account_id',$s['account'])->where('route_fingerprint',$reg->fingerprint($s))->where('chat',$chat)->where('status','!=','erased');
        $rows=$q->where(function($q)use($id,$direction){if($direction!==true)$q->orWhere('remote_id',$id);if($direction!==false)$q->orWhere('outgoing_id',$id);})->limit(2)->get();
        if($rows->count()!==1)return 'ignored';
        $m=$rows->first();$lock=Cache::lock('chichi:conversation:'.$m->scope,200);
        if(!$lock->get())return 'busy';
        try{
            return DB::transaction(function()use($m,$id,$state,$direction){
                $m->refresh();if($m->status==='erased')return 'ignored';
                $incoming=$direction!==true&&$m->remote_id===$id;$outgoing=$direction!==false&&$m->outgoing_id===$id;
                if($incoming===$outgoing)return 'ignored';
                $column=$incoming?'remote_change':'outgoing_change';
                if($m->$column==='deleted'||$m->$column===$state)return 'duplicate';
                $m->update([$column=>$state]);
                if($incoming){
                    ChatMessage::where('scope',$m->scope)->whereIn('id',array_filter([$m->id,$m->merged_into_id]))->whereIn('status',['pending','ready','human_pending'])->update(['status'=>'remote_changed','answer'=>null,'photo_plan'=>null]);
                    if($m->merged_into_id)ChatMessage::whereKey($m->merged_into_id)->where('scope',$m->scope)->whereNull('remote_change')->update(['remote_change'=>'edited']);
                }
                DB::table('conversation_memories')->where('scope',$m->scope)->delete();
                return 'observed';
            });
        }finally{$lock->release();}
    }
}
