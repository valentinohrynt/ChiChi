<?php
namespace App\Services\Commerce;
use Illuminate\Support\Facades\Http;
final class AudioTranscriber
{
    public function transcribe(string $bytes): ?array
    {
        if(config('chichi.transcription.enabled')!==true||!filled(config('chichi.transcription.key'))||strlen($bytes)>5*1024*1024)return null;
        $mime=(new \finfo(FILEINFO_MIME_TYPE))->buffer($bytes);
        $ext=['audio/ogg'=>'ogg','application/ogg'=>'ogg','audio/mp4'=>'m4a','video/mp4'=>'m4a','audio/mpeg'=>'mp3','audio/wav'=>'wav','audio/x-wav'=>'wav','audio/webm'=>'webm','video/webm'=>'webm'][$mime]??null;
        if(!$ext)return null;
        try{
            $r=Http::withToken(config('chichi.transcription.key'))->withoutRedirecting()->connectTimeout(3)->timeout(20)->attach('file',$bytes,'voice.'.$ext,['Content-Type'=>$mime])->post('https://api.openai.com/v1/audio/transcriptions',['model'=>config('chichi.transcription.model')]);
            $text=$r->json('text');
            if(!$r->successful()||!is_string($text)||trim($text)==='')return null;
            return ['type'=>'transcript','text'=>mb_substr(trim($text),0,2000)];
        }catch(\Throwable $e){return null;}
    }
}
