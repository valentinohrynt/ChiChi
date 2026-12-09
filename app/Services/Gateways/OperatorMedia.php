<?php
namespace App\Services\Gateways;
use App\Models\ChatMessage;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\{Cache,Crypt,DB};
use InvalidArgumentException;

final class OperatorMedia
{
    public const MAX=4*1024*1024;
    public static function inspect(UploadedFile $file): array
    {
        if(!$file->isValid()||$file->getSize()<1||$file->getSize()>self::MAX)throw new InvalidArgumentException('Media must be between 1 byte and 4 MiB.');
        $bytes=file_get_contents($file->getRealPath());if(!is_string($bytes)||strlen($bytes)>self::MAX)throw new InvalidArgumentException('Cannot read file.');
        $mime=(new \finfo(FILEINFO_MIME_TYPE))->buffer($bytes);$ext=strtolower($file->getClientOriginalExtension());
        $spec=match(true){
            in_array($mime,['image/jpeg','image/png','image/webp'],true)=>['image',$mime,['image/jpeg'=>'jpg','image/png'=>'png','image/webp'=>'webp'][$mime]],
            $mime==='audio/mpeg'&&$ext==='mp3'=>['audio','audio/mpeg','mp3'],
            in_array($mime,['audio/ogg','application/ogg'],true)&&$ext==='ogg'&&str_contains(substr($bytes,0,256),'OpusHead')=>['audio','audio/ogg','ogg'],
            in_array($mime,['audio/mp4','audio/x-m4a','video/mp4'],true)&&$ext==='m4a'&&substr($bytes,4,4)==='ftyp'=>['audio','audio/mp4','m4a'],
            $mime==='video/mp4'&&$ext==='mp4'&&substr($bytes,4,4)==='ftyp'=>['video','video/mp4','mp4'],
            default=>throw new InvalidArgumentException('Choose JPEG, PNG, WebP, MP3, Ogg Opus, M4A or MP4.'),
        };
        if($spec[0]==='image'){
            $im=@getimagesizefromstring($bytes);
            if(!$im||$im[0]*$im[1]>16000000||($im['mime']??null)!==$mime)throw new InvalidArgumentException('Invalid or oversized image.');
        }
        return ['kind'=>$spec[0],'mime'=>$spec[1],'filename'=>'attachment.'.$spec[2],'bytes'=>$bytes];
    }
    public function queue(ChatMessage $m,UploadedFile $file,string $id,string $actor): void
    {
        if(!\Illuminate\Support\Str::isUuid($id))throw new InvalidArgumentException('Invalid upload key.');
        if(config('queue.default')!=='database'||(config('queue.connections.database.connection')&&config('queue.connections.database.connection')!==config('database.default'))||config('queue.connections.database.after_commit'))throw new InvalidArgumentException('Database queue required.');
        $media=self::inspect($file);
        $lock=Cache::lock('chichi:conversation:'.$m->scope,200);
        if(!$lock->get())throw new InvalidArgumentException('Conversation busy.');
        try{
            $m->refresh();$reg=app(GatewayRegistry::class);$s=$reg->get($m->gateway_id);
            if(!$this->allowed($m,$s,$reg,$media['kind']))throw new InvalidArgumentException('Media unavailable; pause AI first and enable operator media.');
            if(DB::table('operator_media')->where('id',$id)->exists())return;
            if(DB::table('operator_media')->where('scope',$m->scope)->whereIn('status',['queued','sending','unknown'])->exists())throw new InvalidArgumentException('Resolve the earlier media delivery first.');
            DB::transaction(function()use($m,$media,$id,$actor){
                DB::table('operator_media')->insert(['id'=>$id,'message_id'=>$m->id,'scope'=>$m->scope,'kind'=>$media['kind'],'mime'=>$media['mime'],'filename'=>$media['filename'],
                    'ciphertext'=>Crypt::encryptString(base64_encode($media['bytes'])),'status'=>'queued','actor'=>$actor,'created_at'=>now(),'updated_at'=>now()]);
                \App\Jobs\SendOperatorMedia::dispatch($id)->onQueue('chatbot')->beforeCommit();
            });
        }finally{$lock->release();}
    }
    private function allowed(ChatMessage $m,?array $s,GatewayRegistry $reg,string $kind): bool
    {
        if(!config('chichi.enabled')||!$s||!$m->route_fingerprint||!hash_equals($m->route_fingerprint,$reg->fingerprint($s))||$m->account_id!==($s['account']??null)||!in_array($m->status,['human_pending','sent'],true)||$m->remote_change!==null)return false;
        if(!GatewayCapabilities::allows($s,$kind==='image'?'operator_image':'send_'.$kind)||!($reg->adapter($s) instanceof OperatorMediaSender))return false;
        if(!DB::table('conversation_controls')->where('scope',$m->scope)->where('paused',true)->exists())return false;
        $aliases=[$m->sender_id];if($s['type']==='gowa'&&is_string($m->sender_id)&&str_ends_with($m->sender_id,'@s.whatsapp.net'))$aliases[]=strstr($m->sender_id,'@',true);
        $blocked=$s['blocked']??config('chichi.blocked');$allowed=$s['allowed']??config('chichi.allowed');
        return is_array($blocked)&&is_array($allowed)&&!array_intersect($aliases,$blocked)&&(($s['allow_all']??config('chichi.allow_all'))===true||array_intersect($aliases,$allowed));
    }
    public function execute(string $id): void
    {
        $row=DB::table('operator_media')->where('id',$id)->where('status','queued')->first();if(!$row)return;
        $lock=Cache::lock('chichi:conversation:'.$row->scope,200);
        if(!$lock->get())throw new \RuntimeException('Conversation busy.');
        try{
            $row=DB::table('operator_media')->where('id',$id)->where('status','queued')->first();if(!$row)return;
            $m=ChatMessage::find($row->message_id);$reg=app(GatewayRegistry::class);$s=$m?$reg->get($m->gateway_id):null;
            if(!$m||!$this->allowed($m,$s,$reg,$row->kind)){$this->finish($id,'rejected');return;}
            $bytes=base64_decode(Crypt::decryptString($row->ciphertext),true);
            if(!is_string($bytes)||strlen($bytes)>self::MAX){$this->finish($id,'rejected');return;}
            if(DB::table('operator_media')->where('id',$id)->where('status','queued')->update(['status'=>'sending','updated_at'=>now()])!==1)return;
            try{
                $remote=$reg->adapter($s)->sendOperatorMedia($m,$s,['kind'=>$row->kind,'mime'=>$row->mime,'filename'=>$row->filename,'bytes'=>$bytes]);
                $this->finish($id,'sent',$remote);
            }catch(GatewayDeliveryException $e){$this->finish($id,$e->failure->value==='rejected'?'rejected':'unknown');}
            catch(\Throwable $e){$this->finish($id,'unknown');}
        }finally{$lock->release();}
    }
    public function reconcile(ChatMessage $message,string $id,string $outcome,?string $remote,string $actor): bool
    {
        if(!in_array($outcome,['sent','rejected'],true)||($outcome==='sent'&&(!is_string($remote)||!preg_match('/\A[!-~]{1,191}\z/D',$remote))))return false;
        $lock=Cache::lock('chichi:conversation:'.$message->scope,200);
        if(!$lock->get())return false;
        try{
            $row=DB::table('operator_media')->where('scope',$message->scope)->where('id',$id)->first();
            if(!$row||!in_array($row->status,['unknown','sending'],true)||($row->status==='sending'&&\Illuminate\Support\Carbon::parse($row->updated_at)->gt(now()->subMinutes(5))))return false;
            if($outcome==='sent'&&DB::table('operator_media')->where('scope',$message->scope)->where('remote_id',$remote)->where('id','!=',$id)->exists())return false;
            return DB::table('operator_media')->where('id',$id)->where('status',$row->status)->update(['status'=>$outcome,'remote_id'=>$outcome==='sent'?$remote:null,'ciphertext'=>null,'reconciled_by'=>$actor,'reconciled_at'=>now(),'updated_at'=>now()])===1;
        }finally{$lock->release();}
    }
    private function finish(string $id,string $status,?string $remote=null): void
    {
        DB::table('operator_media')->where('id',$id)->update(['status'=>$status,'remote_id'=>$remote,'ciphertext'=>null,'updated_at'=>now()]);
    }
}
