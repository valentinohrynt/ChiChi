<?php
namespace App\Http\Controllers;
use App\Jobs\ExecuteSocialAction;
use App\Services\Gateways\{GatewayRegistry,SocialOperations};
use Illuminate\Http\Request;
use Illuminate\Support\Facades\{Crypt,DB,Validator};

final class SocialController
{
    public function index()
    {
        $comments=DB::table('social_comments')->latest('id')->paginate(20,['*'],'comments');
        $actions=DB::table('social_actions')->latest('created_at')->paginate(20,['*'],'actions');
        $connections=['publish'=>[],'reply'=>[]];
        $registry=app(GatewayRegistry::class);
        foreach($registry->connections() as $id=>$raw){
            try{$s=$registry->get((string)$id);}catch(\InvalidArgumentException $e){continue;}
            if(!$s)continue;
            foreach(['publish'=>'publish_text','reply'=>'reply_comment'] as $kind=>$feature)if(\App\Services\Gateways\GatewayCapabilities::allows($s,$feature))$connections[$kind][]=$id;
        }
        return view('social',compact('comments','actions','connections'));
    }
    public function draft(Request $r)
    {
        $v=Validator::make($r->all(),['gateway'=>'required|string|max:64','kind'=>'required|in:publish,reply','body'=>'required|string|max:4000','comment_id'=>'nullable|integer']);
        if($v->fails())return response('Invalid social draft.',422);
        $d=$v->validated();
        try{app(SocialOperations::class)->create($d['gateway'],$d['kind'],$d['body'],isset($d['comment_id'])?(int)$d['comment_id']:null,$r->attributes->get('operator'));}
        catch(\Throwable $e){return response('Social draft rejected.',422);}
        return redirect('/admin/social');
    }
    public function approve(Request $r,string $id)
    {
        if($r->input('action')!=='approve')return response('Explicit approval required.',422);
        $ok=DB::transaction(function()use($r,$id){
            $draft=DB::table('social_actions')->where('id',$id)->where('status','draft')->first();
            if(!$draft)return false;
            $registry=app(GatewayRegistry::class);
            try{$s=$registry->get($draft->gateway_id);}catch(\InvalidArgumentException $e){return false;}
            if(!$s||!\App\Services\Gateways\GatewayCapabilities::allows($s,$draft->kind==='publish'?'publish_text':'reply_comment')||!hash_equals($draft->route_fingerprint,$registry->fingerprint($s)))return false;
            if(DB::table('social_actions')->where('id',$id)->where('status','draft')->update(['status'=>'queued','approved_by'=>$r->attributes->get('operator'),'updated_at'=>now()])!==1)return false;
            ExecuteSocialAction::dispatch($id)->onQueue('chatbot')->beforeCommit();
            return true;
        });
        return $ok?redirect('/admin/social'):response('Draft no longer available.',409);
    }
}
