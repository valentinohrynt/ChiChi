<?php
namespace App\Http\Controllers;

use App\Jobs\ProcessMessage;
use App\Models\ChatMessage;
use App\Services\Catalog\{CatalogImporter,VectorCatalog};
use App\Services\Commerce\BusinessRequests;
use App\Services\Gateways\{GatewayConfiguration,GatewayRegistry};
use Illuminate\Http\Request;
use Illuminate\Support\Facades\{Cache,DB,Validator};

final class AdminOperationsController
{
    public function catalog(Request $r)
    {
        $q=DB::table('offerings')->orderBy('sku');
        if(is_string($r->query('q'))&&mb_strlen($r->query('q'))<=100)$q->where(fn($b)=>$b->where('sku','like','%'.$r->query('q').'%')->orWhere('name','like','%'.$r->query('q').'%'));
        return view('catalog',['rows'=>$q->paginate(25)->withQueryString(),'edit'=>$r->query('edit')?DB::table('offerings')->where('id',(int)$r->query('edit'))->first():null,'vectorCount'=>DB::table('catalog_vectors')->count(),'runs'=>DB::table('catalog_sync_runs')->latest('id')->limit(10)->get()]);
    }
    public function saveOffering(Request $r)
    {
        $v=Validator::make($r->all(),['id'=>'nullable|integer','sku'=>'required|string|max:100','kind'=>'required|in:product,service','name'=>'required|string|max:255','category'=>'required|string|max:255','description'=>'nullable|string|max:2000','price'=>'nullable|numeric|min:0|max:999999999999','currency'=>'required|regex:/^[A-Z]{3}$/','stock'=>'nullable|integer|min:0|max:2147483647','published'=>'required|boolean','image'=>'nullable|file|max:5120']);
        if($v->fails())return response('Invalid catalog fields.',422);
        $data=$v->validated();$image=$data['image']??null;$id=$data['id']??null;unset($data['image'],$data['id']);
        $data['published']=(bool)$data['published'];$data+=['price'=>null,'stock'=>null,'description'=>null];
        try{
            DB::transaction(function()use($id,$data,$image){
                $old=$id?DB::table('offerings')->where('id',$id)->lockForUpdate()->first():null;
                if($id&&!$old)throw new \RuntimeException('Unknown SKU.');
                if($old&&($old->source_id!==null||$old->sku!==$data['sku']))throw new \RuntimeException('Imported source or immutable SKU.');
                if(!$old&&DB::table('offerings')->where('sku',$data['sku'])->exists())throw new \RuntimeException('SKU already exists.');
                $data['updated_at']=now();
                if($old)DB::table('offerings')->where('id',$id)->update($data);
                else $id=DB::table('offerings')->insertGetId($data+['created_at'=>now()]);
                if($image)app(VectorCatalog::class)->saveImage((int)$id,file_get_contents($image->getRealPath()));
            });
        }catch(\Throwable $e){return response('Catalog update failed. Imported entries must be edited at source; SKU is immutable; verify image format.',422);}
        return redirect('/admin/catalog');
    }
    public function attachImage(Request $r,int $id)
    {
        $v=Validator::make($r->all(),['image'=>'required|file|max:5120']);
        if($v->fails()||!DB::table('offerings')->where('id',$id)->exists())return response('Invalid image or offering.',422);
        try{app(VectorCatalog::class)->saveImage($id,file_get_contents($r->file('image')->getRealPath()));}
        catch(\Throwable $e){return response('Invalid image or storage failure.',422);}
        return redirect('/admin/catalog?edit='.$id);
    }
    public function knowledge(Request $r)
    {
        return view('knowledge',['rows'=>DB::table('knowledge_entries')->orderBy('slug')->paginate(25),'edit'=>$r->query('edit')?DB::table('knowledge_entries')->where('id',(int)$r->query('edit'))->first():null]);
    }
    public function saveKnowledge(Request $r)
    {
        $v=Validator::make($r->all(),['slug'=>'required|string|max:100','title'=>'required|string|max:255','body'=>'required|string|max:3000','published'=>'required|boolean']);
        if($v->fails())return response('Invalid knowledge fields.',422);
        $data=$v->validated();$data['published']=(bool)$data['published'];
        app(CatalogImporter::class)->import(['knowledge'=>[$data]]);
        return redirect('/admin/knowledge');
    }
    public function requests()
    {
        $rows=DB::table('business_requests')->latest('created_at')->paginate(25);
        return view('requests',['rows'=>$rows]);
    }
    public function requestDetail(string $id)
    {
        $row=DB::table('business_requests')->where('id',$id)->first();abort_unless($row,404);
        $details=app(BusinessRequests::class)->details($row);unset($details['code']);
        return view('request-detail',compact('row','details'));
    }
    public function reviewRequest(Request $r,string $id)
    {
        $action=$r->input('action');
        if(!in_array($action,['approved','rejected'],true))return response('Invalid review action.',422);
        // Local staff decision only; no external order/appointment mutation and no automated message.
        if(DB::table('business_requests')->where('id',$id)->where('status','received')->update(['status'=>$action,'updated_at'=>now()])!==1)return response('Request is not awaiting staff review.',409);
        return redirect('/admin/requests/'.$id);
    }
    public function gatewayList()
    {
        $registry=app(GatewayRegistry::class);$config=app(GatewayConfiguration::class);$rows=[];
        foreach($registry->connections() as $id=>$s){
            $valid=true;
            try{$registry->validate($s);}catch(\InvalidArgumentException $e){$valid=false;}
            $rows[]=['id'=>$id,'type'=>$s['type']??'unknown','enabled'=>($s['enabled']??false)===true,'valid'=>$valid,
                'capabilities'=>\App\Services\Gateways\GatewayCapabilities::describe($valid?$s:array_replace($s,['enabled'=>false])),
                'revision'=>$config->revision((string)$id)];
        }
        return view('gateways',compact('rows'));
    }
    public function saveGateway(Request $r)
    {
        $v=Validator::make($r->all(),['id'=>'required|regex:/^[a-z0-9][a-z0-9_-]{0,63}$/','revision'=>'required|string|max:36','action'=>'required|in:save,reset','definition'=>'required_if:action,save|nullable|string|max:65536']);
        if($v->fails())return response('Invalid gateway fields.',422);
        $d=$v->validated();
        try{
            $cfg=app(GatewayConfiguration::class);
            if($d['action']==='reset')$cfg->reset($d['id'],$d['revision']);
            else{
                $data=json_decode($d['definition'],true,32,JSON_THROW_ON_ERROR);
                if(!is_array($data))throw new \RuntimeException('Invalid JSON.');
                $cfg->save($d['id'],$d['revision'],$data);
            }
        }catch(\Throwable $e){return response('Gateway change rejected. Verify schema, credentials and revision. No secret values displayed.',422);}
        return redirect('/admin/gateways');
    }
    public function conversationControl(Request $r,int $id)
    {
        $m=ChatMessage::where('status','!=','erased')->findOrFail($id);
        $action=$r->input('action');
        if(!in_array($action,['pause','resume','reply'],true))return response('Invalid action.',422);
        $lock=Cache::lock('chichi:conversation:'.$m->scope,200);
        if(!$lock->get())return response('Conversation is processing; retry after current turn.',409);
        try{
            DB::transaction(function()use($m,$r,$action){
                $m->refresh();if($m->status==='erased'||$m->remote_change!==null)throw new \RuntimeException('Conversation erased.');
                if($action==='reply'){
                    $m->refresh();
                    $text=$r->input('message');
                    if($m->status!=='human_pending'||!is_string($text)||trim($text)===''||mb_strlen($text)>2000||!DB::table('conversation_controls')->where('scope',$m->scope)->where('paused',true)->exists())throw new \RuntimeException('Manual reply not permitted.');
                    $m->update(['answer'=>trim($text),'manual_reply'=>true,'status'=>'ready']);
                    ProcessMessage::dispatch($m->id)->onQueue('chatbot')->beforeCommit();
                }else DB::table('conversation_controls')->updateOrInsert(['scope'=>$m->scope],['paused'=>$action==='pause','updated_at'=>now()]);
            });
        }catch(\RuntimeException $e){return response('Conversation action rejected.',409);}
        finally{$lock->release();}
        return redirect('/admin/messages/'.$id);
    }
}
