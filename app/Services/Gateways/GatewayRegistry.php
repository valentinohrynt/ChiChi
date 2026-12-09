<?php
namespace App\Services\Gateways;

use InvalidArgumentException;

final class GatewayRegistry
{
    public function connections(): array
    {
        $connections=config('gateways.connections',[]);
        $connections=is_array($connections)?array_replace($connections,app(GatewayConfiguration::class)->all()):$connections;
        if (!is_array($connections)) throw new InvalidArgumentException('Invalid gateway configuration.');
        foreach($connections as $id=>$connection) {
            if (!is_array($connection)) throw new InvalidArgumentException('Invalid connection definition.');
            $connections[$id]['legacy']=false;
        }
        if (!array_key_exists('gowa',$connections) && config('chatbot.gowa.webhook_secret')) {
            $g=config('chatbot.gowa');
            $connections['gowa']=['type'=>'gowa','channel'=>'whatsapp','enabled'=>true,'url'=>$g['url'],'secret'=>$g['webhook_secret'],'auth'=>$g['username']!==''?'basic':'none','username'=>$g['username'],'password'=>$g['password'],'legacy'=>true,'inbound_media'=>false];
            if ($g['device_id']!=='') $connections['gowa']['device']=$g['device_id'];
        }
        return $connections;
    }
    public function get(string $id): ?array
    {
        if (!preg_match('/\A[a-z0-9][a-z0-9_-]{0,63}\z/D',$id)) return null;
        $s=$this->connections()[$id]??null;
        if (!is_array($s)||($s['enabled']??false)!==true) return null;
        return $this->validate($s);
    }
    public function validate(array $s): array
    {
        $type=$s['type']??null;
        if (!in_array($type,['gowa','gramrift','generic'],true)) throw new InvalidArgumentException('Unsupported gateway type.');
        $url=$s['url']??'';
        $u=is_string($url)?parse_url($url):false;
        if (!$u||!in_array($u['scheme']??null,['http','https'],true)||empty($u['host'])||isset($u['user'])||isset($u['pass'])||isset($u['query'])||isset($u['fragment'])) throw new InvalidArgumentException('Invalid gateway URL.');
        if (!is_string($s['secret']??null)||strlen($s['secret'])<32) throw new InvalidArgumentException('Invalid signing secret.');
        if (!in_array($s['auth']??'none',['none','basic','bearer'],true)) throw new InvalidArgumentException('Invalid gateway auth.');
        if (($s['auth']??'none')==='bearer' && (!is_string($s['token']??null)||$s['token']==='')) throw new InvalidArgumentException('Missing bearer token.');
        if (($s['auth']??'none')==='basic' && (!is_string($s['username']??null)||!is_string($s['password']??null)||$s['username']===''||$s['password']==='')) throw new InvalidArgumentException('Missing basic credentials.');
        if (!($s['legacy']??false) && (!is_string($s['account']??null)||!preg_match('/\A[0-9A-Za-z_.:@-]{1,191}\z/D',$s['account']))) throw new InvalidArgumentException('Pin a source account for each connection.');
        if ($type==='gramrift' && (($s['auth']??null)!=='bearer'||!is_string($s['profile']??'default')||!preg_match('/\A[0-9A-Za-z_-]{1,191}\z/D',$s['profile']??'default'))) throw new InvalidArgumentException('GramRift requires a profile-scoped send key.');
        if ($type==='generic') {
            if (!is_string($s['send_path']??null)||!preg_match('~\A/(?:[a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]+\z~D',$s['send_path'])||!is_string($s['id_path']??null)||!preg_match('/\A[A-Za-z0-9_]+(?:\.[A-Za-z0-9_]+)*\z/D',$s['id_path'])) throw new InvalidArgumentException('Generic delivery contract required.');
            $fields=$s['fields']??[];
            if (!is_array($fields)||array_diff(array_keys($fields),['chat','text','reply','account','device'])) throw new InvalidArgumentException('Invalid outbound field mapping.');
            $fields+=['chat'=>'chat_id','text'=>'message'];
            foreach($fields as $field) if(!is_string($field)||!preg_match('/\A[A-Za-z0-9_]{1,64}\z/D',$field)) throw new InvalidArgumentException('Invalid outbound field.');
            if(count(array_unique($fields))!==count($fields)) throw new InvalidArgumentException('Duplicate outbound fields.');
        }
        foreach(['media_download_path','photo_send_path'] as $key){
            if(isset($s[$key])&&($type!=='generic'||!is_string($s[$key])||!preg_match('~\A/(?:[a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]+\z~D',$s[$key])))throw new InvalidArgumentException('Invalid generic media endpoint.');
        }
        if($type==='generic'&&($s['outbound_photos']??false)===true&&!isset($s['photo_send_path']))throw new InvalidArgumentException('Generic photo send path required.');
        foreach(['inbound_media','inbound_audio','inbound_video','outbound_photos','allow_experimental_media','operator_actions','operator_media','operator_preview','observe_changes','observe_receipts'] as $flag)if(isset($s[$flag])&&!is_bool($s[$flag]))throw new InvalidArgumentException('Invalid media capability flag.');
        SocialOperations::validate($s);
        $s['channel']=$s['channel']??match($type){'gowa'=>'whatsapp','gramrift'=>'instagram',default=>'custom'};
        return $s;
    }
    public function adapter(array $s): GatewayAdapter
    {
        return match($s['type']){'gowa'=>new GowaAdapter(),'gramrift'=>new GramRiftAdapter(),'generic'=>new GenericWebhookAdapter()};
    }
    public function fingerprint(array $s): string
    {
        // Ignore credential rotations, but never silently redirect old queued messages.
        return hash('sha256',json_encode(array_intersect_key($s,array_flip(['type','url','account','profile','device','send_path','fields','id_path','status_path','status_value','social','media_download_path','photo_send_path'])),JSON_THROW_ON_ERROR));
    }
}
