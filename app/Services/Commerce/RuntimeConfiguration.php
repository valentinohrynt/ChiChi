<?php
namespace App\Services\Commerce;

use Closure;
use Illuminate\Support\Facades\{Crypt,DB};
use Illuminate\Support\Str;
use RuntimeException;

final class RuntimeConfiguration
{
    private static int $depth=0;

    private const FIELDS=[
        'provider'=>'commerce.provider',
        'openai_model'=>'commerce.openai.model','openai_key'=>'commerce.openai.key','openai_effort'=>'commerce.reasoning_effort',
        'gemini_model'=>'commerce.gemini.model','gemini_key'=>'services.gemini.key','gemini_effort'=>'commerce.gemini.thinking_level',
        'openrouter_model'=>'commerce.openrouter.model','openrouter_key'=>'commerce.openrouter.key','openrouter_effort'=>'commerce.openrouter.effort',
        'business_name'=>'chichi.business.name','business_description'=>'chichi.business.description','assistant_name'=>'chichi.business.assistant',
    ];

    private static function record(): object
    {
        return DB::table('runtime_settings')->where('id',1)->first()??throw new RuntimeException('Runtime settings migration required.');
    }
    private static function decode(?string $ciphertext): array
    {
        if($ciphertext===null)return [];
        $v=json_decode(Crypt::decryptString($ciphertext),true,16,JSON_THROW_ON_ERROR);
        if(!is_array($v)||array_diff_key($v,self::FIELDS))throw new RuntimeException('Invalid runtime settings.');
        return $v;
    }
    public static function effective(?object $record=null): array
    {
        $defaults=[];
        foreach(self::FIELDS as $key=>$path)$defaults[$key]=config($path);
        return array_replace($defaults,self::decode(($record??self::record())->ciphertext));
    }
    public static function publicView(): array
    {
        $r=self::record();$v=self::effective($r);
        foreach(['openai','gemini','openrouter'] as $p){$v[$p.'_key_configured']=filled($v[$p.'_key']);unset($v[$p.'_key']);}
        return ['revision'=>$r->revision,'has_previous'=>(bool)$r->has_previous,'overridden'=>$r->ciphertext!==null,'values'=>$v];
    }
    public static function run(Closure $callback): mixed
    {
        if(self::$depth>0)return $callback();
        $overrides=self::decode(self::record()->ciphertext);$original=[];
        foreach($overrides as $key=>$value){$path=self::FIELDS[$key];$original[$path]=config($path);config([$path=>$value]);}
        self::$depth++;
        try{return $callback();}finally{self::$depth--;config($original);}
    }
    public static function save(string $revision,array $overrides): void
    {
        if(array_diff_key($overrides,self::FIELDS))throw new RuntimeException('Unsupported runtime key.');
        self::mutate($revision,function(object $r)use($overrides){
            return ['ciphertext'=>Crypt::encryptString(json_encode(array_replace(self::decode($r->ciphertext),$overrides),JSON_THROW_ON_ERROR)),'previous_ciphertext'=>$r->ciphertext,'has_previous'=>true];
        });
    }
    public static function reset(string $revision): void
    {
        self::mutate($revision,fn($r)=>['ciphertext'=>null,'previous_ciphertext'=>$r->ciphertext,'has_previous'=>true]);
    }
    public static function rollback(string $revision): void
    {
        self::mutate($revision,function($r){
            if(!$r->has_previous)throw new RuntimeException('No previous settings.');
            return ['ciphertext'=>$r->previous_ciphertext,'previous_ciphertext'=>$r->ciphertext,'has_previous'=>true];
        });
    }
    private static function mutate(string $revision,Closure $change): void
    {
        DB::transaction(function()use($revision,$change){
            $r=DB::table('runtime_settings')->where('id',1)->lockForUpdate()->first();
            if(!$r||$r->revision!==$revision)throw new RuntimeException('Settings have changed. Reload before saving.');
            $data=$change($r)+['revision'=>(string)Str::uuid(),'updated_at'=>now()];
            if(DB::table('runtime_settings')->where('id',1)->where('revision',$revision)->update($data)!==1)throw new RuntimeException('Settings revision conflict.');
        });
    }
}
