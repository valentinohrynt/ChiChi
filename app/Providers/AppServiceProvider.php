<?php
namespace App\Providers;
use App\Services\Commerce\{ModelProvider,ConfiguredProvider};
use Illuminate\Support\ServiceProvider;
class AppServiceProvider extends ServiceProvider
{
    public function boot(): void
    {
        \Illuminate\Support\Facades\Event::listen(\Illuminate\Console\Events\CommandStarting::class,function($e){
            if(!str_starts_with((string)$e->command,'migrate')&&!in_array($e->command,['db:wipe','db:seed'],true))return;
            $connection=$e->input->hasOption('database')?$e->input->getOption('database'):null;
            if(($connection?:config('database.default'))==='catalog_readonly')throw new \RuntimeException('Catalog connection is SELECT-only; migrations and seeds are forbidden.');
        });
    }
    public function register(): void {$this->app->bind(ModelProvider::class,ConfiguredProvider::class);}
}
