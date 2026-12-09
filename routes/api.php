<?php
use App\Http\Controllers\GatewayWebhookController;
use Illuminate\Support\Facades\Route;

Route::post('/webhooks/{gateway}',GatewayWebhookController::class)->where('gateway','[a-z0-9][a-z0-9_-]{0,63}');
