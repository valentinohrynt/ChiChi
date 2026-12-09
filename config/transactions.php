<?php
return [
    'enabled'=>env('CHICHI_REQUESTS_ENABLED',false),
    'mode'=>env('CHICHI_REQUESTS_MODE','local'),
    'url'=>env('CHICHI_REQUESTS_URL'),
    'token'=>env('CHICHI_REQUESTS_TOKEN'),
    'expiry_minutes'=>15,
];
