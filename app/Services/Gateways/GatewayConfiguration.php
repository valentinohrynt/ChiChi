<?php
namespace App\Services\Gateways;

use Illuminate\Support\Facades\{Crypt,DB};
use Illuminate\Support\Str;
use RuntimeException;

final class GatewayConfiguration
{
    public function all(): array
    {
        $out=[];
        foreach(DB::table('gateway_overrides')->get() as $r){
            $v=json_decode(Crypt::decryptString($r->ciphertext),true,32,JSON_THROW_ON_ERROR);
            if(!is_array($v))throw new RuntimeException('Invalid gateway override.');
            $out[$r->connection_id]=$v;
        }
        return $out;
    }
    public function revision(string $id): string {return DB::table('gateway_overrides')->where('connection_id',$id)->value('revision')??'env';}
    public function save(string $id,string $revision,array $data): void
    {
        if(!preg_match('/\A[a-z0-9][a-z0-9_-]{0,63}\z/D',$id))throw new RuntimeException('Invalid connection ID.');
        $allowed=['type','channel','enabled','url','account','device','profile','secret','auth','username','password','token','allowed','blocked','allow_all','inbound_media','inbound_audio','inbound_video','outbound_photos','allow_experimental_media','operator_actions','operator_media','operator_preview','observe_changes','observe_receipts','social','media_download_path','photo_send_path','send_path','id_path','status_path','status_value','fields'];
        if(array_diff(array_keys($data),$allowed)||!is_bool($data['enabled']??null))throw new RuntimeException('Invalid gateway keys.');
        foreach(['allowed','blocked'] as $k)if(isset($data[$k])&&(!is_array($data[$k])||!array_is_list($data[$k])||count($data[$k])>1000||array_filter($data[$k],fn($v)=>!is_string($v)||strlen($v)>191)))throw new RuntimeException('Invalid sender list.');
        foreach(['allow_all','inbound_media','inbound_audio','inbound_video','outbound_photos','allow_experimental_media','operator_actions','operator_media','operator_preview','observe_changes','observe_receipts'] as $k)if(isset($data[$k])&&!is_bool($data[$k]))throw new RuntimeException('Invalid boolean.');
        app(GatewayRegistry::class)->validate(array_replace($data,['enabled'=>true,'legacy'=>false]));
        DB::transaction(function()use($id,$revision,$data){
            $row=DB::table('gateway_overrides')->where('connection_id',$id)->lockForUpdate()->first();
            if(($row->revision??'env')!==$revision)throw new RuntimeException('Gateway revision changed.');
            $values=['ciphertext'=>Crypt::encryptString(json_encode($data,JSON_THROW_ON_ERROR)),'revision'=>(string)Str::uuid(),'updated_at'=>now()];
            if($row){
                if(DB::table('gateway_overrides')->where('connection_id',$id)->where('revision',$revision)->update($values)!==1)throw new RuntimeException('Revision conflict.');
            }else DB::table('gateway_overrides')->insert($values+['connection_id'=>$id,'created_at'=>now()]);
        });
    }
    public function reset(string $id,string $revision): void
    {
        if($revision==='env'||DB::table('gateway_overrides')->where('connection_id',$id)->where('revision',$revision)->delete()!==1)throw new RuntimeException('Revision conflict.');
    }
}
