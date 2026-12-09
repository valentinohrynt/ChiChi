<?php
use App\Http\Controllers\GowaWebhookController;
use App\Http\Middleware\VerifyGowaSignature;
use Illuminate\Support\Facades\Route;

Route::post('/webhooks/gowa', GowaWebhookController::class)->middleware(VerifyGowaSignature::class);
