<?php
namespace App\Services\Commerce;
use App\Models\ChatMessage;
use Illuminate\Support\Facades\{Cache,DB};

final class ConversationRetention
{
    public function erase(string $scope,?string $before=null): int
    {
        $lock=Cache::lock('chichi:conversation:'.$scope,200);
        if(!$lock->get())return 0;
        try{
            return DB::transaction(function()use($scope,$before){
                $q=ChatMessage::where('scope',$scope)->where('status','!=','erased');
                if((clone $q)->whereIn('status',['pending','ready','sending','human_pending','delivery_unknown'])->exists()
                    ||(clone $q)->whereIn('photo_status',['sending','unknown'])->exists()
                    ||DB::table('operator_media')->where('scope',$scope)->whereIn('status',['queued','sending','unknown'])->exists()
                    ||DB::table('business_requests')->where('scope',$scope)->whereIn('status',['draft','processing','unknown','received'])->exists())return 0;
                if($before!==null&&(clone $q)->where('created_at','>=',$before)->exists())return 0;
                $max=(clone $q)->max('id');if(!$max||(clone $q)->where('id','<=',$max)->count()>5000)return 0;
                $count=0;
                // Preserve deduplication keys, scope hash and record IDs. Never replay erased webhooks.
                $q->where('id','<=',$max)->chunkById(100,function($rows)use(&$count){
                    foreach($rows as $m){
                        $m->update(['question'=>'[Erased]','answer'=>null,'buffered_question'=>null,'transcript'=>null,'photo_plan'=>null,'photo_receipts'=>null,
                            'preference_snapshot'=>null,'attachment_id'=>null,'quoted_id'=>null,'media_type'=>null,'photo_status'=>null,'remote_receipt'=>null,'remote_change'=>null,'outgoing_change'=>null,
                            'device'=>'erased','chat'=>'erased','remote_id'=>'erased','outgoing_id'=>null,'target'=>null,'sender_id'=>null,'account_id'=>null,'route_fingerprint'=>null,'status'=>'erased']);
                        $count++;
                    }
                });
                DB::table('operator_media')->where('scope',$scope)->delete();
                DB::table('conversation_memories')->where('scope',$scope)->delete();
                DB::table('conversation_controls')->where('scope',$scope)->delete();
                return $count;
            });
        }finally{$lock->release();}
    }
    public function prune(int $days): int
    {
        if($days<1||$days>3650)return 0;
        $cutoff=now()->subDays($days)->toDateTimeString();$count=0;
        $scopes=DB::table('chat_messages')->where('status','!=','erased')->groupBy('scope')->havingRaw('MAX(created_at) < ?',[$cutoff])->orderByRaw('MAX(created_at)')->limit(30)->pluck('scope');
        foreach($scopes as $scope)$count+=$this->erase($scope,$cutoff);
        return $count;
    }
}
