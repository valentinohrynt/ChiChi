<?php
namespace App\Services\Commerce;

use App\Models\ChatMessage;
use Illuminate\Support\Facades\DB;

final class ConversationContext
{
    public function collect(ChatMessage $message): void
    {
        $seconds=min(5,max(0,(int)config('chichi.debounce_seconds',2)));
        if(!$seconds||$message->quoted_id!==null||$message->media_type!==null||$message->buffered_question!==null||BusinessRequests::command($message->question)!==null)return;
        DB::transaction(function()use($message,$seconds){
            $first=ChatMessage::whereKey($message->id)->lockForUpdate()->first();
            if(!$first||$first->status!=='pending'||$first->buffered_question!==null)return;
            $rows=ChatMessage::where('scope',$first->scope)->where('id','>',$first->id)->orderBy('id')->limit(5)->lockForUpdate()->get();
            $parts=[$first->question];$ids=[];
            foreach($rows as $row){
                if($row->status!=='pending'||$row->remote_change!==null||BusinessRequests::command($row->question)!==null||$row->quoted_id!==null||$row->media_type!==null||$row->route_fingerprint!==$first->route_fingerprint||$row->created_at->gt($first->created_at->copy()->addSeconds($seconds)))break;
                $next=implode("\n",[...$parts,$row->question]);
                if(mb_strlen($next)>2000)break;
                $parts[]=$row->question;$ids[]=$row->id;
            }
            if($ids){
                $first->update(['buffered_question'=>implode("\n",$parts)]);
                ChatMessage::whereIn('id',$ids)->update(['status'=>'merged','merged_into_id'=>$first->id]);
            }
        });
        $message->refresh();
    }
    public function history(ChatMessage $message): array
    {
        $minutes=min(1440,max(1,(int)config('chichi.session_minutes',30)));
        $turns=min(20,max(1,(int)config('chichi.history_turns',10)));
        return ChatMessage::where('scope',$message->scope)->where('id','<',$message->id)->where('status','sent')->whereNull('remote_change')->whereNull('outgoing_change')
            ->where('created_at','>=',$message->created_at->copy()->subMinutes($minutes))
            ->latest('id')->limit($turns)->get()->reverse()->values()
            ->map(fn($m)=>['customer'=>$m->transcript?($m->buffered_question??$m->question)."\n[Voice transcript: ".$m->transcript."]":($m->buffered_question??$m->question),'assistant'=>$m->answer])->all();
    }
    public function quoted(ChatMessage $message): ?array
    {
        if(!$message->quoted_id)return null;
        $row=ChatMessage::where('scope',$message->scope)->where('id','<',$message->id)->where('status','sent')->whereNull('remote_change')->whereNull('outgoing_change')
            ->where(fn($q)=>$q->where('outgoing_id',$message->quoted_id)->orWhere('remote_id',$message->quoted_id))->latest('id')->first();
        if(!$row){
            $candidates=ChatMessage::where('scope',$message->scope)->where('id','<',$message->id)->where('status','sent')->whereNull('remote_change')->whereNull('outgoing_change')->whereNotNull('photo_receipts')->latest('id')->limit(50)->get();
            foreach($candidates as $candidate)foreach($candidate->photo_receipts??[] as $receipt)if(($receipt['id']??null)===$message->quoted_id)return ['resolved'=>true,'customer'=>$candidate->question,'assistant'=>$candidate->answer,'quoted_sku'=>$receipt['sku']];
        }
        return $row?['resolved'=>true,'customer'=>$row->buffered_question??$row->question,'assistant'=>$row->answer]:['resolved'=>false];
    }
}
