<?php
return [
    'provider'=>env('AI_PROVIDER','openrouter'),
    'reasoning_effort'=>'low','max_calls'=>5,'deadline_seconds'=>90,
    'openai'=>['key'=>env('OPENAI_API_KEY'),'model'=>env('OPENAI_MODEL'),'timeout'=>30],
    'gemini'=>['model'=>env('GEMINI_MODEL'),'thinking_level'=>'low','timeout'=>30,'deadline_seconds'=>90],
    'openrouter'=>['key'=>env('OPENROUTER_API_KEY'),'model'=>env('OPENROUTER_MODEL'),'sort'=>'latency','effort'=>env('OPENROUTER_EFFORT','low'),'timeout'=>30,'deadline_seconds'=>90],
];
