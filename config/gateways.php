<?php
// Keep the optional JSON file in private storage, never in public/ or Git.
$file=env('CHICHI_GATEWAYS_FILE');
$raw=env('CHICHI_GATEWAYS','{}');
if(is_string($file)&&trim($file)!==''){
    $absolute=str_starts_with($file,'/')||preg_match('/\A[A-Za-z]:[\/\\\\]/',$file);
    $path=$absolute?$file:base_path($file);
    if(!is_file($path)||!is_readable($path))throw new RuntimeException('Gateway configuration file is unreadable.');
    $raw=file_get_contents($path);
}
return ['connections'=>json_decode((string)$raw,true,32,JSON_THROW_ON_ERROR)];
