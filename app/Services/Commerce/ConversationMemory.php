<?php
namespace App\Services\Commerce;
use App\Models\ChatMessage;
use Illuminate\Support\Facades\{Crypt,DB};

final class ConversationMemory
{
    public function read(ChatMessage $m): array
    {
        if(!config('chichi.memory_enabled'))return [];
        $r=DB::table('conversation_memories')->where('scope',$m->scope)->first();
        if(!$r||$r->last_message_id >= $m->id||now()->diffInDays(\Illuminate\Support\Carbon::parse($r->updated_at),true)>30)return [];
        return ['preferences'=>$r->preferences?json_decode(Crypt::decryptString($r->preferences),true,16,JSON_THROW_ON_ERROR):[],
            'older_context'=>$r->summary?Crypt::decryptString($r->summary):'',
            'ai_summary'=>config('chichi.ai_summary_enabled')&&$r->ai_summary&&$r->summary_message_id<$m->id&&$r->summarized_at&&\Illuminate\Support\Carbon::parse($r->summarized_at)->gte(now()->subDays(30))?Crypt::decryptString($r->ai_summary):''];
    }
    public function remember(ChatMessage $m): void
    {
        if(!config('chichi.memory_enabled')||$m->status!=='sent')return;
        // Extractive summary, not a model-generated assertion. Never copy confirmation codes or transaction reviews.
        $older=ChatMessage::where('scope',$m->scope)->where('status','sent')->whereNull('remote_change')->whereNull('outgoing_change')->where('id','<',$m->id)
            ->where('created_at','>=',now()->subDays(30))->latest('id')->skip(10)->take(12)->get()->reverse();
        $parts=[];
        foreach($older as $row){
            if(BusinessRequests::command($row->question)!==null||str_contains((string)$row->answer,'CONFIRM '))continue;
            $q=preg_replace('/[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}|\+?\d[\d .-]{7,}\d/iu','[redacted]',mb_substr($row->buffered_question??$row->question,0,200));
            $parts[]='Customer: '.$q;
        }
        $old=$this->read($m);$prefs=$m->preference_snapshot??($old['preferences']??[]);
        DB::table('conversation_memories')->updateOrInsert(['scope'=>$m->scope],[
            'preferences'=>Crypt::encryptString(json_encode($prefs,JSON_THROW_ON_ERROR)),
            'summary'=>Crypt::encryptString(mb_substr(implode("\n",$parts),0,2000)),
            'last_message_id'=>$m->id,'updated_at'=>now(),
        ]);
    }
}
