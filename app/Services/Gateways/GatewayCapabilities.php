<?php
namespace App\Services\Gateways;

/**
 * Contract assessment, not a live health check. Never infer support from a
 * platform name or accept a user-defined override of a native adapter's abilities.
 */
final class GatewayCapabilities
{
    public const FEATURES=['receive_text','send_text','quoted_reply','receive_image','receive_pdf','receive_audio','receive_video','send_image','operator_image','send_video','send_audio','reaction','typing','mark_read','read_receipt','observe_changes','receive_comment','reply_comment','publish_text','publish_story','publish_reels'];

    public static function describe(array $s): array
    {
        $type=$s['type']??'';
        $generic=$type==='generic';
        $native=in_array($type,['gowa','gramrift'],true);
        $rows=[];
        foreach(self::FEATURES as $feature)$rows[$feature]=['contract'=>'unsupported','enabled'=>false];
        $add=function(string $feature,string $contract,bool $configured=true)use(&$rows,$s){
            $rows[$feature]=['contract'=>$contract,'enabled'=>($s['enabled']??false)===true&&$configured&&in_array($contract,['native','experimental','adapter'],true)];
        };
        if($native||$generic){
            $contract=$native?'native':'adapter';
            foreach(['receive_text','send_text'] as $feature)$add($feature,$contract);
            $add('quoted_reply',$type==='gramrift'?'experimental':$contract,$type!=='generic'||isset($s['fields']['reply']));
        }
        if($type==='gowa'||($generic&&isset($s['media_download_path']))){
            foreach(['receive_image','receive_pdf'] as $feature)$add($feature,$type==='gowa'?'native':'adapter',($s['inbound_media']??false)===true);
        }
        if($type==='gramrift')$add('receive_image','experimental',($s['inbound_media']??false)===true&&($s['allow_experimental_media']??false)===true);
        if($native)$add('receive_video',$type==='gowa'?'native':'experimental',($s['inbound_video']??false)===true&&($s['operator_preview']??false)===true&&($type!=='gramrift'||($s['allow_experimental_media']??false)===true));
        if($native)$add('receive_audio',$type==='gowa'?'native':'experimental',($s['inbound_audio']??false)===true&&config('chichi.transcription.enabled')===true&&filled(config('chichi.transcription.key'))&&($type!=='gramrift'||($s['allow_experimental_media']??false)===true));
        if($type==='gowa'||$type==='gramrift'||($generic&&isset($s['photo_send_path']))){
            $add('send_image',match($type){'gowa'=>'native','gramrift'=>'experimental',default=>'adapter'},
                config('chichi.recommendation_photos')===true&&($s['outbound_photos']??false)===true&&($type!=='gramrift'||($s['allow_experimental_media']??false)===true));
        }
        if($type==='gramrift'){
            foreach(['reaction','typing','mark_read'] as $feature)$add($feature,'upstream_only',false);
            // The profile-scoped send key cannot call mutation endpoints except text/media.
        }
        if($type==='gowa'){
            foreach(['reaction','typing','mark_read'] as $feature)$add($feature,'native',($s['operator_actions']??false)===true);

        }
        if($native)foreach(['operator_image','send_video','send_audio'] as $feature)$add($feature,$type==='gowa'?'native':'experimental',($s['operator_media']??false)===true&&($type!=='gramrift'||($s['allow_experimental_media']??false)===true));
        if($native)$add('observe_changes',$type==='gowa'?'native':'experimental',($s['observe_changes']??false)===true);
        if($native)$add('read_receipt',$type==='gowa'?'native':'experimental',($s['observe_receipts']??false)===true);
        if($generic&&is_array($s['social']??null)){
            if(($s['social']['comments']??false)===true)$add('receive_comment','adapter');
            if(isset($s['social']['reply_path']))$add('reply_comment','adapter');
            if(isset($s['social']['publish_path']))$add('publish_text','adapter');
        }
        return $rows;
    }
    public static function allows(array $s,string $feature): bool
    {
        return self::describe($s)[$feature]['enabled']??false;
    }
    public static function enabledFeatures(array $s): array
    {
        return array_keys(array_filter(self::describe($s),fn($row)=>$row['enabled']));
    }
}
