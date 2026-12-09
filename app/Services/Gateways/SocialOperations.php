<?php
namespace App\Services\Gateways;
use Illuminate\Support\Facades\{Crypt,DB,Http};
use Illuminate\Support\Str;
use InvalidArgumentException;

final class SocialOperations
{
    public static function validate(array $s): void
    {
        if(!array_key_exists('social',$s))return;
        $v=$s['social'];
        if(($s['type']??null)!=='generic'||!is_array($v)||array_diff(array_keys($v),['comments','publish_path','reply_path']))throw new InvalidArgumentException('Social operations require a compatible generic gateway.');
        if(isset($v['comments'])&&!is_bool($v['comments']))throw new InvalidArgumentException('Invalid comment capability.');
        foreach(['publish_path','reply_path'] as $k)if(isset($v[$k])&&(!is_string($v[$k])||!preg_match('~\A/(?:[a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]+\z~D',$v[$k])))throw new InvalidArgumentException('Invalid social endpoint.');
    }
    public function ingest(string $gateway,array $s,array $event,GatewayRegistry $registry): string
    {
        if(!GatewayCapabilities::allows($s,'receive_comment'))return 'ignored';
        if(($event['device_id']??null)!==($s['account']??null))return 'account_mismatch';
        $p=$event['payload']??null;
        if(!is_array($p)||($p['is_from_me']??null)!==false)return 'ignored';
        foreach(['id','post_id','from'] as $key)if(!is_string($p[$key]??null)||!preg_match('/\A[!-~]{1,191}\z/D',$p[$key]))return 'invalid';
        if(!is_string($p['body']??null)||trim($p['body'])===''||mb_strlen($p['body'])>4000)return 'invalid';
        $allowed=$s['allowed']??config('chichi.allowed');$blocked=$s['blocked']??config('chichi.blocked');
        if(!is_array($allowed)||!is_array($blocked)||in_array($p['from'],$blocked,true)||(($s['allow_all']??config('chichi.allow_all'))!==true&&!in_array($p['from'],$allowed,true)))return 'ignored';
        $key=hash('sha256',json_encode([$gateway,$s['account'],$p['id']],JSON_THROW_ON_ERROR));
        $n=DB::table('social_comments')->insertOrIgnore(['event_key'=>$key,'gateway_id'=>$gateway,'account_id'=>$s['account'],'remote_id'=>$p['id'],'post_id'=>$p['post_id'],'body'=>Crypt::encryptString($p['body']),'route_fingerprint'=>$registry->fingerprint($s),'created_at'=>now(),'updated_at'=>now()]);
        return $n?'stored':'duplicate';
    }
    public function create(string $gateway,string $kind,string $body,?int $comment,string $actor): string
    {
        $reg=app(GatewayRegistry::class);$s=$reg->get($gateway);
        $key=match($kind){'publish'=>'publish_path','reply'=>'reply_path',default=>throw new InvalidArgumentException('Unknown action.')};
        if(!$s||!GatewayCapabilities::allows($s,$kind==='publish'?'publish_text':'reply_comment')||!isset($s['social'][$key])||trim($body)===''||mb_strlen($body)>4000)throw new InvalidArgumentException('Capability not configured.');
        $fp=$reg->fingerprint($s);
        if($kind==='reply'){
            $c=DB::table('social_comments')->where('id',$comment)->where('gateway_id',$gateway)->where('account_id',$s['account'])->where('route_fingerprint',$fp)->first();
            if(!$c)throw new InvalidArgumentException('Comment not found in current account.');
        }elseif($comment!==null)throw new InvalidArgumentException('Unexpected comment.');
        $id=(string)Str::uuid();
        DB::table('social_actions')->insert(['id'=>$id,'gateway_id'=>$gateway,'account_id'=>$s['account'],'kind'=>$kind,'comment_id'=>$comment,'body'=>Crypt::encryptString(trim($body)),'route_fingerprint'=>$fp,'status'=>'draft','created_by'=>$actor,'created_at'=>now(),'updated_at'=>now()]);
        return $id;
    }
    public function execute(string $id): void
    {
        $r=DB::table('social_actions')->where('id',$id)->where('status','queued')->first();
        if(!$r)return;
        if(!config('chichi.enabled')){DB::table('social_actions')->where('id',$id)->where('status','queued')->update(['status'=>'disabled','updated_at'=>now()]);return;}
        $reg=app(GatewayRegistry::class);$s=$reg->get($r->gateway_id);
        $path=$s['social'][$r->kind==='publish'?'publish_path':'reply_path']??null;
        if(!$s||!$path||!GatewayCapabilities::allows($s,$r->kind==='publish'?'publish_text':'reply_comment')||!hash_equals($r->route_fingerprint,$reg->fingerprint($s))){
            DB::table('social_actions')->where('id',$id)->where('status','queued')->update(['status'=>'gateway_unavailable','updated_at'=>now()]);return;
        }
        $payload=['account_id'=>$r->account_id,'text'=>Crypt::decryptString($r->body)];
        if($r->kind==='reply'){
            $c=DB::table('social_comments')->where('id',$r->comment_id)->where('gateway_id',$r->gateway_id)->where('account_id',$r->account_id)->first();
            if(!$c){DB::table('social_actions')->where('id',$id)->where('status','queued')->update(['status'=>'rejected','updated_at'=>now()]);return;}
            $payload+=['comment_id'=>$c->remote_id,'post_id'=>$c->post_id];
        }
        if(DB::table('social_actions')->where('id',$id)->where('status','queued')->update(['status'=>'sending','updated_at'=>now()])!==1)return;
        try{
            $req=Http::acceptJson()->withoutRedirecting()->connectTimeout(5)->timeout(15)->withHeaders(['Idempotency-Key'=>$id]);
            $req=match($s['auth']??'none'){'basic'=>$req->withBasicAuth($s['username'],$s['password']),'bearer'=>$req->withToken($s['token']),'none'=>$req};
            $response=$req->post(rtrim($s['url'],'/').$path,$payload);
            $external=$response->json('id');
            $ok=in_array($response->status(),[200,201],true)&&$response->json('status')==='confirmed'&&is_string($external)&&preg_match('/\A[!-~]{1,191}\z/D',$external);
            $state=$ok?'sent':(in_array($response->status(),[400,422],true)&&$response->json('status')==='rejected'?'rejected':'unknown');
            DB::table('social_actions')->where('id',$id)->update(['status'=>$state,'external_id'=>$ok?$external:null,'updated_at'=>now()]);
        }catch(\Throwable $e){DB::table('social_actions')->where('id',$id)->update(['status'=>'unknown','updated_at'=>now()]);}
    }
}
