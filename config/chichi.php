<?php
$csv = fn ($key) => array_values(array_filter(array_map('trim', explode(',', (string) env($key,'')))));
return [
    'enabled'=>env('CHICHI_ENABLED',false),
    'recommendation_photos'=>env('CHICHI_RECOMMENDATION_PHOTOS',false),
    'transcription'=>['enabled'=>env('CHICHI_TRANSCRIPTION_ENABLED',false),'key'=>env('CHICHI_TRANSCRIPTION_API_KEY'),'model'=>env('CHICHI_TRANSCRIPTION_MODEL','gpt-4o-mini-transcribe')],
    'ai_summary_enabled'=>env('CHICHI_AI_SUMMARY_ENABLED',false),
    'retention_days'=>env('CHICHI_RETENTION_DAYS',0),
    'memory_enabled'=>env('CHICHI_MEMORY_ENABLED',false),
    'session_minutes'=>env('CHICHI_SESSION_MINUTES',30),
    'history_turns'=>env('CHICHI_HISTORY_TURNS',10),
    'debounce_seconds'=>env('CHICHI_DEBOUNCE_SECONDS',2),
    'recover_ready'=>env('CHICHI_RECOVER_READY',true),
    'allow_all'=>env('CHICHI_ALLOW_ALL_SENDERS',false),
    'allowed'=>$csv('CHICHI_ALLOWED_SENDERS'),
    'blocked'=>$csv('CHICHI_BLOCKED_SENDERS'),
    'business'=>['name'=>env('CHICHI_BUSINESS_NAME','My Business'),'description'=>env('CHICHI_BUSINESS_DESCRIPTION',''),'assistant'=>env('CHICHI_BOT_NAME','ChiChi')],
    'admin'=>['username'=>env('CHICHI_ADMIN_USERNAME',''),'password'=>env('CHICHI_ADMIN_PASSWORD','')],
];
