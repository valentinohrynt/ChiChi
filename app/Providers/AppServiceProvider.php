<?php
namespace App\Providers;
use App\Services\Commerce\{ModelProvider,ConfiguredProvider};
use Illuminate\Support\ServiceProvider;
class AppServiceProvider extends ServiceProvider
{
    public function register(): void {$this->app->bind(ModelProvider::class,ConfiguredProvider::class);}
}
