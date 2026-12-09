<?php
return ['gowa'=>[
    'url'=>env('GOWA_URL','http://127.0.0.1:3000'),
    'username'=>env('GOWA_USERNAME',''),
    'password'=>env('GOWA_PASSWORD',''),
    'webhook_secret'=>env('GOWA_WEBHOOK_SECRET',''),
    'device_id'=>env('GOWA_DEVICE_ID',''),
]];
