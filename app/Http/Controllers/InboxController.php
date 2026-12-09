<?php
namespace App\Http\Controllers;
use App\Models\ChatMessage;
use App\Services\Commerce\ConversationRetention;
use App\Services\Gateways\{GatewayRegistry,GatewayCapabilities,GowaAdapter};
use Illuminate\Http\Request;
use Illuminate\Support\Facades\{Cache,DB};

final class InboxController
{
    private function filters(Request $r)
    {
        $q=ChatMessage::query()->where('status','!=','erased');
        $gateway=$r->query('gateway');$status=$r->query('status');
        if(is_string($gateway)&&preg_match('/\A[a-z0-9][a-z0-9_-]{0,63}\z/D',$gateway))$q->where('gateway_id',$gateway);
        if(is_string($status)&&in_array($status,['pending','ready','sent','human_pending','delivery_unknown','failed','delivery_rejected','delivery_deferred','remote_changed'],true))$q->where('status',$status);
        return $q;
    }
    public function index(Request $r)
    {
        $q=$this->filters($r);
        $rows=$q->latest('id')->paginate(30,['id','gateway_id','status','created_at','remote_receipt','scope','media_type'])->withQueryString();
        $gateways=DB::table('chat_messages')->where('status','!=','erased')->distinct()->orderBy('gateway_id')->pluck('gateway_id');
        return view('messages',compact('rows','gateways'));
    }
    public function poll(Request $r)
    {
        // Local DB only, never poll Instagram or WhatsApp from dashboard refreshes.
        $rows=$this->filters($r)->latest('id')->paginate(30,['id','gateway_id','status','created_at','updated_at','remote_receipt','scope','media_type']);
        return response()->json(['page'=>$rows->currentPage(),'last'=>$rows->lastPage(),'total'=>$rows->total(),'rows'=>$rows->getCollection()->map(fn($m)=>['id'=>$m->id,'gateway'=>$m->gateway_id,'state'=>$m->status,'receipt'=>$m->remote_receipt,'scope'=>substr($m->scope,0,8),'media'=>$m->media_type,'created'=>$m->created_at?->toDateTimeString(),'updated'=>$m->updated_at?->toDateTimeString()])->values()]);
    }
    public function detail(int $id)
    {
        $message=ChatMessage::where('status','!=','erased')->findOrFail($id);
        $paused=DB::table('conversation_controls')->where('scope',$message->scope)->where('paused',true)->exists();
        $history=ChatMessage::where('scope',$message->scope)->where('status','!=','erased')->latest('id')->limit(30)->get()->reverse();
        $registry=app(GatewayRegistry::class);$s=null;
        try{$s=$registry->get($message->gateway_id);}catch(\InvalidArgumentException $e){}
        $capabilities=$s&&$message->route_fingerprint&&hash_equals($message->route_fingerprint,$registry->fingerprint($s))?GatewayCapabilities::enabledFeatures($s):[];
        $memory=null;
        if(request()->attributes->get('operator_role')==='admin'&&config('chichi.memory_enabled')){
            $stored=DB::table('conversation_memories')->where('scope',$message->scope)->first();
            if($stored&&$stored->ai_summary)$memory=['text'=>\Illuminate\Support\Facades\Crypt::decryptString($stored->ai_summary),'updated'=>$stored->summarized_at];
        }
        $preview=($s['operator_preview']??false)===true&&$capabilities!==[];
        $operatorMedia=DB::table('operator_media')->where('scope',$message->scope)->latest('created_at')->limit(30)->get(['id','kind','status','receipt','created_at','message_id','reconciled_at']);
        return view('message',compact('message','paused','history','capabilities','memory','operatorMedia','preview'));
    }
    public function action(Request $r,int $id)
    {
        $m=ChatMessage::where('status','!=','erased')->findOrFail($id);
        $action=$r->input('action');$value=$r->input('value');
        if($action==='reaction'&&$r->has('value')&&$value===null)$value='';
        if(!in_array($action,['read','reaction','typing'],true)||($action==='reaction'&&(!is_string($value)||!in_array($value,['👍','❤️','🙏','😊','✅',''],true)))||($action==='typing'&&!in_array($value,['start','stop'],true)))return response('Invalid action.',422);
        $lock=Cache::lock('chichi:conversation:'.$m->scope,200);
        if(!$lock->get())return response('Conversation busy.',409);
        try{
            $m->refresh();
            if($m->status==='erased'||$m->remote_change!==null||!config('chichi.enabled'))return response('Action unavailable.',409);
            $reg=app(GatewayRegistry::class);$s=$reg->get($m->gateway_id);
            if(!$s||!$m->route_fingerprint||!hash_equals($m->route_fingerprint,$reg->fingerprint($s))||$m->account_id!==($s['account']??null)||!($reg->adapter($s) instanceof GowaAdapter))return response('Action not supported by this connection.',422);
            if(!GatewayCapabilities::allows($s,match($action){'read'=>'mark_read','reaction'=>'reaction','typing'=>'typing'}))return response('Action disabled.',422);
            $ok=$reg->adapter($s)->operatorAction($m,$s,$action,$value);
            return $ok?redirect('/admin/messages/'.$id):response('Gateway did not confirm. Check remotely before repeating.',502);
        }catch(\Throwable $e){return response('Gateway outcome uncertain; do not blindly repeat.',502);}
        finally{$lock->release();}
    }
    public function attachment(int $id)
    {
        $m=ChatMessage::where('status','!=','erased')->findOrFail($id);
        abort_if($m->remote_change!==null,404);
        $reg=app(GatewayRegistry::class);
        try{
            $s=$reg->get($m->gateway_id);
            abort_unless($s&&$m->account_id===($s['account']??null)&&$m->route_fingerprint&&hash_equals($m->route_fingerprint,$reg->fingerprint($s)),404);
            $adapter=$reg->adapter($s);
            abort_unless(($s['operator_preview']??false)===true&&$adapter instanceof \App\Services\Gateways\AttachmentReader&&GatewayCapabilities::allows($s,match($m->media_type){'image'=>'receive_image','document'=>'receive_pdf','audio'=>'receive_audio','video'=>'receive_video',default=>'unsupported'}),404);
            $file=$adapter->attachment($m,$s);
        }catch(\InvalidArgumentException $e){abort(404);}
        abort_unless($file,404);
        $ext=match($file['mime']){'image/jpeg'=>'jpg','image/png'=>'png','image/webp'=>'webp','application/pdf'=>'pdf','audio/ogg'=>'ogg','audio/mp4'=>'m4a','audio/mpeg'=>'mp3','audio/webm'=>'webm','video/mp4'=>'mp4',default=>'wav'};
        return response($file['bytes'],200,['Content-Type'=>$file['mime'],'Content-Disposition'=>($ext==='pdf'?'attachment':'inline').'; filename="attachment.'.$ext.'"','Cache-Control'=>'no-store, private','X-Content-Type-Options'=>'nosniff','Content-Security-Policy'=>"default-src 'none'; sandbox"]);
    }
    public function upload(Request $r,int $id)
    {
        abort_unless(in_array($r->attributes->get('operator_role'),['admin','support'],true),403);
        $r->validate(['upload_id'=>'required|uuid','file'=>'required|file|max:4096']);
        $m=ChatMessage::where('status','!=','erased')->findOrFail($id);
        try{app(\App\Services\Gateways\OperatorMedia::class)->queue($m,$r->file('file'),$r->input('upload_id'),$r->attributes->get('operator'));}
        catch(\InvalidArgumentException $e){return response($e->getMessage(),422);}
        return redirect('/admin/messages/'.$id);
    }
    public function reconcileMedia(Request $r,int $id,string $upload)
    {
        abort_unless($r->attributes->get('operator_role')==='admin',403);
        $r->validate(['confirmation'=>'required|in:VERIFIED','outcome'=>'required|in:sent,rejected','remote_id'=>'nullable|string|max:191']);
        $m=ChatMessage::where('status','!=','erased')->findOrFail($id);
        $ok=app(\App\Services\Gateways\OperatorMedia::class)->reconcile($m,$upload,$r->input('outcome'),$r->input('remote_id'),$r->attributes->get('operator'));
        return $ok?redirect('/admin/messages/'.$id):response('Reconciliation unavailable. Verify the remote outcome first.',409);
    }
    public function erase(Request $r,int $id)
    {
        abort_unless($r->attributes->get('operator_role')==='admin',403);
        if($r->input('confirmation')!=='ERASE')return response('Type ERASE to confirm.',422);
        $m=ChatMessage::findOrFail($id);
        return app(ConversationRetention::class)->erase($m->scope)>0?redirect('/admin/messages'):response('Conversation busy, unresolved delivery/request, or no remaining content.',409);
    }
    public function summary(Request $r,int $id)
    {
        abort_unless($r->attributes->get('operator_role')==='admin',403);
        if(!config('chichi.memory_enabled')||!config('chichi.ai_summary_enabled'))return response('AI summary disabled.',422);
        $m=ChatMessage::where('status','!=','erased')->findOrFail($id);
        \App\Jobs\SummarizeConversation::dispatch($m->scope)->onQueue('chatbot');
        return redirect('/admin/messages/'.$id);
    }
    public function analytics()
    {
        $from=now()->subDays(30);
        $usage=DB::table('ai_usage')->where('created_at','>=',$from)->selectRaw('provider,model,count(*) as calls,sum(input_tokens) as inputs,sum(output_tokens) as outputs,avg(duration_ms) as latency,sum(cost_usd) as cost,count(cost_usd) as cost_samples')->groupBy('provider','model')->get();
        $messages=DB::table('chat_messages')->where('created_at','>=',$from)->where('status','!=','erased')->selectRaw('gateway_id,status,count(*) as total')->groupBy('gateway_id','status')->get();
        return view('analytics',compact('usage','messages'));
    }
}
