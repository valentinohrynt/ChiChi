<?php
return [
    'sources'=>json_decode((string)env('CHICHI_CATALOG_SOURCES','{}'),true,32,JSON_THROW_ON_ERROR),
    'sync_enabled'=>env('CHICHI_CATALOG_SYNC_ENABLED',false),
    'vector'=>[
        'enabled'=>env('CHICHI_VECTOR_ENABLED',false),
        'voyage_key'=>env('VOYAGE_API_KEY'),
        'model'=>env('VOYAGE_MULTIMODAL_MODEL','voyage-multimodal-3'),
        'revision'=>env('CHICHI_VECTOR_REVISION','1'),
        'qdrant_url'=>env('QDRANT_URL','http://127.0.0.1:6333'),
        'qdrant_key'=>env('QDRANT_API_KEY'),
        'collection'=>env('QDRANT_COLLECTION','chichi_catalog'),
        'min_score'=>env('CHICHI_VECTOR_MIN_SCORE',0.35),
        'auto_index'=>env('CHICHI_VECTOR_AUTO_INDEX',false),
    ],
];
