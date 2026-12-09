<?php

use Illuminate\Foundation\Application;
use Illuminate\Foundation\Configuration\Middleware;

return Application::configure(basePath: dirname(__DIR__))
    ->withRouting(api: __DIR__.'/../routes/api.php', web: __DIR__.'/../routes/web.php', commands: __DIR__.'/../routes/console.php', health: '/up')
    ->withMiddleware(function (Middleware $middleware): void {})
    ->withSchedule(function (\Illuminate\Console\Scheduling\Schedule $schedule): void {
        if(config('catalog.sync_enabled'))$schedule->command('chichi:catalog-sync')->everyFifteenMinutes()->withoutOverlapping(15);
        if(config('catalog.vector.enabled')&&config('catalog.vector.auto_index'))$schedule->command('chichi:vector-index --limit=20')->everyTenMinutes()->withoutOverlapping(120);
        if((int)config('chichi.retention_days')>0)$schedule->command('chichi:retention-prune')->daily()->withoutOverlapping(60);
        $schedule->command('chichi:recover-ready')->everyMinute()->withoutOverlapping(3);
    })
    ->withExceptions()->create();
