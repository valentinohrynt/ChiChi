<?php
use App\Http\Controllers\AdminSettingsController;
use App\Http\Middleware\AdminAccess;
use App\Models\ChatMessage;
use App\Services\Commerce\RuntimeConfiguration;
use App\Services\Gateways\GatewayRegistry;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Route;

Route::get('/',fn()=>response('ChiChi — AI business assistant',200));
Route::middleware([AdminAccess::class,'throttle:20,1'])->group(function(){
    Route::get('/admin',function(){
        $v=RuntimeConfiguration::publicView()['values'];
        return view('admin',['name'=>$v['business_name'],'enabled'=>config('chichi.enabled'),'provider'=>$v['provider'],'offerings'=>DB::table('offerings')->where('published',true)->count(),'knowledge'=>DB::table('knowledge_entries')->where('published',true)->count(),'states'=>DB::table('chat_messages')->selectRaw('gateway_id, status, count(*) as total')->groupBy('gateway_id','status')->get(),'gateways'=>collect(app(GatewayRegistry::class)->connections())->map(fn($s,$id)=>['id'=>$id,'type'=>$s['type']??'unknown','enabled'=>($s['enabled']??false)===true])->values()]);
    });
    Route::get('/admin/settings',[AdminSettingsController::class,'show']);
    Route::post('/admin/settings',[AdminSettingsController::class,'save']);
    Route::get('/admin/messages',function(Request $r){
        $gateway=$r->query('gateway');
        $q=ChatMessage::query();
        if(is_string($gateway)&&preg_match('/\A[a-z0-9][a-z0-9_-]{0,63}\z/D',$gateway))$q->where('gateway_id',$gateway);
        // Metadata only in the listing. Decrypt content only on an explicit detail request.
        return view('messages',['rows'=>$q->latest('id')->paginate(30,['id','gateway_id','status','created_at'])->withQueryString()]);
    });
    Route::get('/admin/messages/{id}',fn(int $id)=>view('message',['message'=>ChatMessage::findOrFail($id)]))->whereNumber('id');
});
