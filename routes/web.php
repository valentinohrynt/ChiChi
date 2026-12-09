<?php
use App\Http\Controllers\{AdminSettingsController,AdminOperationsController};
use App\Http\Middleware\AdminAccess;
use App\Models\ChatMessage;
use App\Services\Commerce\RuntimeConfiguration;
use App\Services\Gateways\GatewayRegistry;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Route;

Route::get('/',fn()=>view('welcome'));
Route::get('/docs/{page?}',[\App\Http\Controllers\DocumentationController::class,'show'])->where('page','[A-Z]+\\.md');
Route::middleware([AdminAccess::class,'throttle:20,1'])->group(function(){
    Route::get('/admin',function(){
        $v=RuntimeConfiguration::publicView()['values'];
        return view('admin',['name'=>$v['business_name'],'enabled'=>config('chichi.enabled'),'provider'=>$v['provider'],'offerings'=>DB::table('offerings')->where('published',true)->count(),'knowledge'=>DB::table('knowledge_entries')->where('published',true)->count(),'states'=>DB::table('chat_messages')->where('status','!=','erased')->selectRaw('gateway_id, status, count(*) as total')->groupBy('gateway_id','status')->get(),'gateways'=>collect(app(GatewayRegistry::class)->connections())->map(fn($s,$id)=>['id'=>$id,'type'=>$s['type']??'unknown','enabled'=>($s['enabled']??false)===true])->values()]);
    });
    Route::get('/admin/social',[\App\Http\Controllers\SocialController::class,'index']);
    Route::post('/admin/social',[\App\Http\Controllers\SocialController::class,'draft']);
    Route::post('/admin/social/{id}',[\App\Http\Controllers\SocialController::class,'approve'])->whereUuid('id');
    Route::get('/admin/settings',[AdminSettingsController::class,'show']);
    Route::post('/admin/settings',[AdminSettingsController::class,'save']);
    Route::get('/admin/messages',[\App\Http\Controllers\InboxController::class,'index']);
    Route::get('/admin/messages/poll',[\App\Http\Controllers\InboxController::class,'poll']);
    Route::get('/admin/messages/{id}',[\App\Http\Controllers\InboxController::class,'detail'])->whereNumber('id');
    Route::get('/admin/messages/{id}/attachment',[\App\Http\Controllers\InboxController::class,'attachment'])->whereNumber('id');
    Route::post('/admin/messages/{id}/media/{upload}/reconcile',[\App\Http\Controllers\InboxController::class,'reconcileMedia'])->whereNumber('id')->whereUuid('upload');
    Route::post('/admin/messages/{id}/upload',[\App\Http\Controllers\InboxController::class,'upload'])->whereNumber('id');
    Route::post('/admin/messages/{id}/action',[\App\Http\Controllers\InboxController::class,'action'])->whereNumber('id');
    Route::post('/admin/messages/{id}/erase',[\App\Http\Controllers\InboxController::class,'erase'])->whereNumber('id');
    Route::post('/admin/messages/{id}/summary',[\App\Http\Controllers\InboxController::class,'summary'])->whereNumber('id');
    Route::get('/admin/analytics',[\App\Http\Controllers\InboxController::class,'analytics']);
    Route::post('/admin/messages/{id}/control',[AdminOperationsController::class,'conversationControl'])->whereNumber('id');
    Route::get('/admin/catalog',[AdminOperationsController::class,'catalog']);
    Route::post('/admin/catalog',[AdminOperationsController::class,'saveOffering']);
    Route::post('/admin/catalog/{id}/image',[AdminOperationsController::class,'attachImage'])->whereNumber('id');
    Route::get('/admin/knowledge',[AdminOperationsController::class,'knowledge']);
    Route::post('/admin/knowledge',[AdminOperationsController::class,'saveKnowledge']);
    Route::get('/admin/requests',[AdminOperationsController::class,'requests']);
    Route::get('/admin/requests/{id}',[AdminOperationsController::class,'requestDetail'])->whereUuid('id');
    Route::post('/admin/requests/{id}',[AdminOperationsController::class,'reviewRequest'])->whereUuid('id');
    Route::get('/admin/gateways',[AdminOperationsController::class,'gatewayList']);
    Route::post('/admin/gateways',[AdminOperationsController::class,'saveGateway']);
});
