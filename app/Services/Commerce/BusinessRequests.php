<?php
namespace App\Services\Commerce;

use App\Models\ChatMessage;
use Illuminate\Support\Facades\{Crypt,DB,Http};
use Illuminate\Support\Str;
use InvalidArgumentException;
use RuntimeException;

final class BusinessRequests
{
    public function enabled(): bool {return config('transactions.enabled')===true;}

    // The only deterministic text protocol is the explicit transaction confirmation,
    // not intent classification. Never use a model tool to submit an actual request.
    public static function command(string $text): ?array
    {
        if(!preg_match('/\A(CONFIRM|CANCEL) ([A-F0-9]{12})\z/iD',trim($text),$m))return null;
        return [strtoupper($m[1]),strtoupper($m[2])];
    }
    private function fingerprint(): string
    {
        $mode=config('transactions.mode');
        if(!in_array($mode,['local','http'],true))throw new RuntimeException('Invalid request adapter.');
        $url=config('transactions.url');
        if($mode==='http'){
            $u=is_string($url)?parse_url($url):false;
            if(!$u||($u['scheme']??null)!=='https'||empty($u['host'])||isset($u['user'])||isset($u['pass'])||isset($u['fragment']))throw new RuntimeException('HTTPS request endpoint required.');
        }
        return hash('sha256',json_encode([$mode,$url],JSON_THROW_ON_ERROR));
    }
    public function prepare(ChatMessage $m,string $kind,array $items,?string $slot): string
    {
        if(!$this->enabled()||!in_array($kind,['checkout','booking','quotation'],true)||!array_is_list($items)||count($items)<1||count($items)>5)throw new InvalidArgumentException('Request unavailable or invalid.');
        if($kind==='booking'){
            if(!is_string($slot)||!preg_match('/\A\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:\d{2})\z/D',$slot))throw new InvalidArgumentException('A requested date/time including timezone is required.');
            $parsed=\DateTimeImmutable::createFromFormat('Y-m-d\TH:i:sP',str_replace('Z','+00:00',$slot));
            if(!$parsed||(\DateTimeImmutable::getLastErrors()!==false)||$parsed->getTimestamp()<=time())throw new InvalidArgumentException('Invalid or past requested slot.');
        }elseif($slot!==null)throw new InvalidArgumentException('Slot only applies to booking.');
        $lines=[];$currency=null;$total=0;$seen=[];
        foreach($items as $item){
            if(!is_array($item)||count($item)!==2||!is_string($item['sku']??null)||!is_int($item['quantity']??null)||$item['quantity']<1||$item['quantity']>100||isset($seen[$item['sku']]))throw new InvalidArgumentException('Invalid or repeated SKU/quantity.');
            $row=DB::table('offerings')->where('sku',$item['sku'])->where('published',true)->first();
            if(!$row||($kind==='booking'&&$row->kind!=='service')||($kind==='checkout'&&($row->kind!=='product'||$row->price===null||$row->stock===null||$row->stock<$item['quantity'])))throw new InvalidArgumentException('SKU, price or availability not confirmed.');
            if($currency!==null&&$currency!==$row->currency)throw new InvalidArgumentException('Use one currency per request.');
            $currency=$row->currency;$seen[$item['sku']]=true;
            $price=$row->price===null?null:number_format((float)$row->price,2,'.','');
            $lines[]=['sku'=>$row->sku,'name'=>$row->name,'quantity'=>$item['quantity'],'price'=>$price,'currency'=>$currency,'kind'=>$row->kind];
            if($price!==null)$total+=(int)str_replace('.','',$price)*$item['quantity'];
        }
        $details=['items'=>$lines,'slot'=>$slot,'currency'=>$currency,'total_minor'=>$kind==='checkout'?$total:null];
        $route=$this->fingerprint();
        return DB::transaction(function()use($m,$kind,$details,$route){
            $existing=DB::table('business_requests')->where('review_message_id',$m->id)->first();
            if($existing){
                if($existing->status!=='draft'||$existing->scope!==$m->scope)throw new InvalidArgumentException('Review no longer active.');
                return $this->review($existing);
            }
            if(DB::table('business_requests')->where('scope',$m->scope)->whereIn('status',['processing','unknown'])->exists())throw new InvalidArgumentException('An earlier request needs reconciliation.');
            DB::table('business_requests')->where('scope',$m->scope)->where('status','draft')->update(['status'=>'superseded','updated_at'=>now()]);
            $code=strtoupper(bin2hex(random_bytes(6)));$id=(string)Str::uuid();
            $details['code']=$code;
            DB::table('business_requests')->insert(['id'=>$id,'scope'=>$m->scope,'gateway_id'=>$m->gateway_id,'review_message_id'=>$m->id,'kind'=>$kind,'status'=>'draft','code_hash'=>hash('sha256',$code),'details'=>Crypt::encryptString(json_encode($details,JSON_THROW_ON_ERROR)),'route_fingerprint'=>$route,'expires_at'=>now()->addMinutes(15),'created_at'=>now(),'updated_at'=>now()]);
            return $this->review(DB::table('business_requests')->where('id',$id)->first());
        });
    }
    public function details(object $row): array {return json_decode(Crypt::decryptString($row->details),true,32,JSON_THROW_ON_ERROR);}
    private function review(object $row): string
    {
        $d=$this->details($row);
        $lines=array_map(fn($i)=>$i['name'].' ('.$i['sku'].') × '.$i['quantity'].($i['price']===null?' — quote required':' — '.$i['currency'].' '.$i['price'].' / unit'),$d['items']);
        return strtoupper($row->kind)." REQUEST REVIEW / TINJAUAN PERMINTAAN\n".implode("\n",$lines)
            .($d['total_minor']!==null?"\nItem subtotal: ".$d['currency'].' '.number_format($d['total_minor']/100,2,'.',''):'')
            .($d['slot']!==null?"\nRequested time: ".$d['slot']:'')
            ."\nNo payment, inventory reservation or confirmed appointment yet. / Belum ada pembayaran, reservasi stok, atau jadwal terkonfirmasi."
            ."\nReply exactly / Balas persis: CONFIRM ".$d['code']."\nCancel / Batal: CANCEL ".$d['code']."\nExpires in 15 minutes from creation.";
    }
    public function apply(ChatMessage $m,array $command): string
    {
        if(!$this->enabled())return 'Request processing is disabled. / Pemrosesan permintaan dinonaktifkan.';
        [$action,$code]=$command;
        $row=DB::table('business_requests')->where('scope',$m->scope)->where('code_hash',hash('sha256',$code))->first();
        if(!$row)return 'No matching request in this conversation. / Permintaan tidak ditemukan.';
        // A code only authorizes the review which was actually delivered to this conversation.
        if($row->status!=='draft')return $this->receipt($row);
        $review=ChatMessage::whereKey($row->review_message_id)->where('scope',$m->scope)->where('status','sent')->first();
        if(!$review||!str_contains((string)$review->answer,'CONFIRM '.$code))return 'Review not delivered. / Tinjauan belum terkirim.';
        if(now()->greaterThanOrEqualTo(\Illuminate\Support\Carbon::parse($row->expires_at))){
            DB::table('business_requests')->where('id',$row->id)->where('status','draft')->update(['status'=>'expired','updated_at'=>now()]);
            return 'Review expired. Please request a new one. / Tinjauan kedaluwarsa.';
        }
        if($action==='CANCEL'){
            DB::table('business_requests')->where('id',$row->id)->where('status','draft')->update(['status'=>'cancelled','updated_at'=>now()]);
            return 'Request cancelled. / Permintaan dibatalkan.';
        }
        if(!hash_equals($row->route_fingerprint,$this->fingerprint()))return 'Request destination changed. Please request a new review.';
        $d=$this->details($row);
        foreach($d['items'] as $i){
            $current=DB::table('offerings')->where('sku',$i['sku'])->where('published',true)->first();
            $price=$current&&$current->price!==null?number_format((float)$current->price,2,'.',''):null;
            if(!$current||$current->kind!==$i['kind']||$current->currency!==$i['currency']||$price!==$i['price']||($row->kind==='checkout'&&($current->stock===null||$current->stock<$i['quantity']))){
                DB::table('business_requests')->where('id',$row->id)->where('status','draft')->update(['status'=>'changed','updated_at'=>now()]);
                return 'Catalog changed. Please request a new review. / Data berubah; minta tinjauan baru.';
            }
        }
        if($d['slot']!==null&&strtotime($d['slot'])<=time())return 'Requested time has passed. Please request a new review.';
        $state=config('transactions.mode')==='local'?'received':'processing';
        if(DB::table('business_requests')->where('id',$row->id)->where('status','draft')->update(['status'=>$state,'confirmation_message_id'=>$m->id,'updated_at'=>now()])!==1)return $this->receipt(DB::table('business_requests')->where('id',$row->id)->first());
        if($state==='processing'){
            try{
                unset($d['code']);
                $req=Http::acceptJson()->withoutRedirecting()->connectTimeout(5)->timeout(15)->withHeaders(['Idempotency-Key'=>$row->id]);
                if(filled(config('transactions.token')))$req=$req->withToken(config('transactions.token'));
                $r=$req->post(config('transactions.url'),['request_id'=>$row->id,'kind'=>$row->kind,'gateway_id'=>$m->gateway_id,'account_id'=>$m->account_id,'conversation_id'=>$m->chat,'sender_id'=>$m->sender_id,'details'=>$d]);
                $external=$r->json('request_id');
                // "accepted" means a request received by the business, not a paid order or booked slot.
                if(in_array($r->status(),[200,201],true)&&in_array($r->json('status'),['accepted','confirmed'],true)&&is_string($external)&&preg_match('/\A[!-~]{1,191}\z/D',$external)){
                    DB::table('business_requests')->where('id',$row->id)->update(['status'=>$r->json('status')==='confirmed'?'confirmed':'received','external_id'=>$external,'updated_at'=>now()]);
                }elseif(in_array($r->status(),[400,422],true)&&$r->json('status')==='rejected'){
                    DB::table('business_requests')->where('id',$row->id)->update(['status'=>'rejected','updated_at'=>now()]);
                }else DB::table('business_requests')->where('id',$row->id)->update(['status'=>'unknown','updated_at'=>now()]);
            }catch(\Throwable $e){DB::table('business_requests')->where('id',$row->id)->update(['status'=>'unknown','updated_at'=>now()]);}
        }
        return $this->receipt(DB::table('business_requests')->where('id',$row->id)->first());
    }
    private function receipt(object $row): string
    {
        return 'Request '.$row->id.': '.match($row->status){
            'received'=>'received for business review; not paid or guaranteed booked. / Diterima untuk ditinjau petugas.',
            'processing','unknown'=>'outcome uncertain; contact staff and do not repeat. / Status belum pasti, hubungi petugas.',
            'confirmed'=>'confirmed by the business system (reference: '.$row->external_id.'). Payment status not verified. / Dikonfirmasi sistem bisnis; status pembayaran belum diverifikasi.',
            'approved'=>'approved by staff. / Disetujui petugas.',
            default=>$row->status.'. / Status: '.$row->status,
        };
    }
}
