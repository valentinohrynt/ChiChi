<?php
namespace App\Services\Gateways;
use Illuminate\Support\Facades\DB;

final class ReceiptObserver
{
    public function observe(string $id,array $s,array $event,GatewayRegistry $registry): bool
    {
        if(!GatewayCapabilities::allows($s,'read_receipt')||($event['device_id']??null)!==($s['account']??null))return false;
        $p=$event['payload']??null;if(!is_array($p))return false;
        if($s['type']==='gowa'&&($event['event']??null)==='message.ack'){
            $sender=$p['from']??null;$ids=$p['ids']??null;$state=$p['receipt_type']??null;
            if(!is_string($sender)||!preg_match('/\A[0-9]+@(s\.whatsapp\.net|lid)\z/D',$sender)||!is_array($ids)||!array_is_list($ids)||count($ids)>100||!in_array($state,['delivered','read','played'],true))return false;
            foreach($ids as $remote)if(is_string($remote)&&strlen($remote)<=191)$this->mark($id,$s,$sender,$remote,$state,$registry);
            return true;
        }
        // GramRift receipt payload identifiers are transport-dependent; only exact
        // observed outgoing message IDs and a matching sender/conversation can update.
        if($s['type']==='gramrift'&&($event['event']??null)==='message.read'){
            if(isset($event['profile_id'])&&$event['profile_id']!==($s['profile']??'default'))return false;
            $chat=$p['thread_fbid']??$p['chat_id']??null;$sender=$p['sender_id']??$p['from']??null;$remote=$p['message_id']??null;
            if(!is_string($chat)||!is_string($sender)||!is_string($remote)||!preg_match('/\A[0-9]{1,191}\z/D',$chat)||!preg_match('/\A[0-9]{1,191}\z/D',$sender)||!preg_match('/\A[!-~]{1,191}\z/D',$remote)||$sender===$s['account'])return false;
            $this->mark($id,$s,$chat,$remote,'read',$registry,$sender);
            return true;
        }
        return false;
    }
    private function mark(string $gateway,array $s,string $chat,string $remote,string $state,GatewayRegistry $registry,?string $sender=null): void
    {
        $q=DB::table('chat_messages')->where('gateway_id',$gateway)->where('account_id',$s['account'])->where('route_fingerprint',$registry->fingerprint($s))->where('chat',$chat)->where('sender_id',$sender??$chat)->where('outgoing_id',$remote)->where('status','sent');
        if($state==='delivered')$q->whereNull('remote_receipt');
        elseif($state==='read')$q->where(fn($q)=>$q->whereNull('remote_receipt')->orWhere('remote_receipt','delivered'));
        $q->update(['remote_receipt'=>$state,'updated_at'=>now()]);
        // Operator media has independent receipts; it is never treated as a text reply.
        $media=DB::table('operator_media')->where('remote_id',$remote)->where('status','sent')->whereIn('message_id',DB::table('chat_messages')->select('id')->where('gateway_id',$gateway)->where('account_id',$s['account'])->where('route_fingerprint',$registry->fingerprint($s))->where('chat',$chat)->where('sender_id',$sender??$chat)->where('status','!=','erased'));
        if($state==='delivered')$media->whereNull('receipt');
        elseif($state==='read')$media->where(fn($q)=>$q->whereNull('receipt')->orWhere('receipt','delivered'));
        $media->update(['receipt'=>$state,'updated_at'=>now()]);
    }
}
