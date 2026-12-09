<?php
namespace App\Services\Gateways;
final class InboundAttachment
{
    public static function validate(string $bytes,string $kind): ?array
    {
        if(strlen($bytes)<1||strlen($bytes)>5*1024*1024)return null;
        $mime=(new \finfo(FILEINFO_MIME_TYPE))->buffer($bytes);
        if($kind==='image'){
            $img=@getimagesizefromstring($bytes);
            if(!$img||$img[0]*$img[1]>16000000||$mime!==($img['mime']??null)||!in_array($mime,['image/jpeg','image/png','image/webp'],true))return null;
        }elseif($kind==='document'){
            if($mime!=='application/pdf'||!str_starts_with($bytes,'%PDF-'))return null;
        }elseif($kind==='audio'){
            if(!in_array($mime,['audio/ogg','application/ogg','audio/mp4','audio/x-m4a','audio/mpeg','audio/wav','audio/x-wav','audio/webm','video/mp4','video/webm'],true))return null;
            if($mime==='application/ogg')$mime='audio/ogg';
            if($mime==='video/mp4'||$mime==='audio/x-m4a')$mime='audio/mp4';
            if($mime==='video/webm')$mime='audio/webm';
        }elseif($kind==='video'){
            if($mime!=='video/mp4'||substr($bytes,4,4)!=='ftyp')return null;
        }else return null;
        return ['bytes'=>$bytes,'mime'=>$mime];
    }
    public static function model(?array $file,string $kind): ?array
    {
        if(!$file||$kind==='video')return null;
        if($kind==='audio')return app(\App\Services\Commerce\AudioTranscriber::class)->transcribe($file['bytes']);
        $data='data:'.$file['mime'].';base64,'.base64_encode($file['bytes']);
        return $kind==='document'?['type'=>'input_file','filename'=>'customer-document.pdf','file_data'=>$data]:['type'=>'input_image','image_url'=>$data];
    }
}
