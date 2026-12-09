<?php
return [
    'default' => env('DB_CONNECTION', 'sqlite'),
    'connections' => [
        'catalog_readonly'=>['driver'=>env('CATALOG_DB_DRIVER','mysql'),'host'=>env('CATALOG_DB_HOST'),'port'=>env('CATALOG_DB_PORT',3306),'database'=>env('CATALOG_DB_DATABASE'),'username'=>env('CATALOG_DB_USERNAME'),'password'=>env('CATALOG_DB_PASSWORD'),'charset'=>'utf8mb4','prefix'=>'','strict'=>true,'sslmode'=>env('CATALOG_DB_SSLMODE','require'),'options'=>extension_loaded('pdo_mysql') && env('CATALOG_DB_DRIVER','mysql')==='mysql' ? array_filter([PDO::MYSQL_ATTR_SSL_CA=>env('CATALOG_DB_SSL_CA')]) : []],
        'sqlite' => ['driver'=>'sqlite', 'database'=>env('DB_DATABASE', database_path('database.sqlite')), 'prefix'=>'', 'foreign_key_constraints'=>true, 'busy_timeout'=>5000],
        'mysql' => ['driver'=>'mysql','url'=>env('DB_URL'),'host'=>env('DB_HOST','127.0.0.1'),'port'=>env('DB_PORT','3306'),'database'=>env('DB_DATABASE','chichi'),'username'=>env('DB_USERNAME','root'),'password'=>env('DB_PASSWORD',''),'charset'=>'utf8mb4','collation'=>'utf8mb4_unicode_ci','prefix'=>'','strict'=>true,'options'=>extension_loaded('pdo_mysql') ? array_filter([PDO::MYSQL_ATTR_SSL_CA=>env('MYSQL_ATTR_SSL_CA')]) : []],
        'pgsql' => ['driver'=>'pgsql','url'=>env('DB_URL'),'host'=>env('DB_HOST','127.0.0.1'),'port'=>env('DB_PORT','5432'),'database'=>env('DB_DATABASE','chichi'),'username'=>env('DB_USERNAME','postgres'),'password'=>env('DB_PASSWORD',''),'charset'=>'utf8','prefix'=>'','search_path'=>'public','sslmode'=>env('DB_SSLMODE','prefer')],
    ],
    'migrations'=>['table'=>'migrations','update_date_on_publish'=>true],
];
