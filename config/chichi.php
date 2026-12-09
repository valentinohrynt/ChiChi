<?php
$csv = fn ($key) => array_values(array_filter(array_map('trim', explode(',', (string) env($key,'')))));
return [
    'enabled'=>env('CHICHI_ENABLED',false),
    'allow_all'=>env('CHICHI_ALLOW_ALL_SENDERS',false),
    'allowed'=>$csv('CHICHI_ALLOWED_SENDERS'),
    'blocked'=>$csv('CHICHI_BLOCKED_SENDERS'),
    'business'=>['name'=>env('CHICHI_BUSINESS_NAME','My Business'),'description'=>env('CHICHI_BUSINESS_DESCRIPTION',''),'assistant'=>env('CHICHI_BOT_NAME','ChiChi')],
    'admin'=>['username'=>env('CHICHI_ADMIN_USERNAME',''),'password'=>env('CHICHI_ADMIN_PASSWORD','')],
];
