<?php
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Route;

Route::get('/',fn()=>response('ChiChi — AI business assistant',200));
Route::get('/admin',function(Request $request){
    $user=(string)config('chichi.admin.username'); $password=(string)config('chichi.admin.password');
    if($user===''||strlen($password)<16) abort(404);
    if(!hash_equals($user,(string)$request->getUser())||!hash_equals($password,(string)$request->getPassword())) return response('Authentication required',401,['WWW-Authenticate'=>'Basic realm="ChiChi"','Cache-Control'=>'no-store']);
    return response()->view('admin',['name'=>config('chichi.business.name'),'enabled'=>config('chichi.enabled'),'provider'=>config('commerce.provider'),'offerings'=>DB::table('offerings')->where('published',true)->count(),'knowledge'=>DB::table('knowledge_entries')->where('published',true)->count(),'states'=>DB::table('chat_messages')->selectRaw('gateway_id, status, count(*) as total')->groupBy('gateway_id','status')->get(),'gateways'=>collect(app(\App\Services\Gateways\GatewayRegistry::class)->connections())->map(fn($s,$id)=>['id'=>$id,'type'=>$s['type']??'unknown','enabled'=>($s['enabled']??false)===true])->values()])->header('Cache-Control','no-store');
})->middleware('throttle:20,1');
