<?php
use Illuminate\Support\Facades\Artisan;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Validator;

Artisan::command('chichi:import {file}',function(){
    $raw=file_get_contents($this->argument('file'));
    $data=json_decode($raw,true,32,JSON_THROW_ON_ERROR);
    if(!is_array($data))throw new \InvalidArgumentException('Invalid import.');
    $count=app(\App\Services\Catalog\CatalogImporter::class)->import($data);
    $this->info('Imported offerings: '.$count);
})->purpose('Import reviewed public catalog and business knowledge from JSON');

Artisan::command('chichi:status',function(){
    $this->table(['Gateway','State','Count'],DB::table('chat_messages')->selectRaw('gateway_id, status, count(*) as total')->groupBy('gateway_id','status')->get()->map(fn($r)=>[$r->gateway_id,$r->status,$r->total])->all());
})->purpose('Inspect message delivery states without exposing customer data');


Artisan::command('chichi:recover-ready {--dry-run}',function(){
    if(!config('chichi.enabled')||!config('chichi.recover_ready')){$this->info('Recovery disabled.');return;}
    $rows=\App\Models\ChatMessage::where('status','ready')->where('updated_at','<',now()->subMinutes(5))->orderBy('id')->limit(100)->get();
    foreach($rows as $row){
        if(!$this->option('dry-run')) \App\Jobs\ProcessMessage::dispatch($row->id)->onQueue('chatbot');
    }
    $this->info(($this->option('dry-run')?'Eligible: ':'Queued: ').$rows->count());
})->purpose('Recover stale prepared replies only; never resend uncertain deliveries');

Artisan::command('chichi:gateways',function(){
    $registry=app(\App\Services\Gateways\GatewayRegistry::class);
    $rows=[];
    foreach($registry->connections() as $id=>$s){
        try{$configured=$registry->get((string)$id)!==null;$state=$configured?'configured':'disabled';}
        catch(\InvalidArgumentException $e){$state='invalid: '.$e->getMessage();}
        $rows[]=[$id,$s['type']??'unknown',$state,'/api/webhooks/'.$id];
    }
    $this->table(['Connection','Type','Configuration','Webhook path'],$rows);
})->purpose('Validate gateway configuration without revealing credentials');


Artisan::command('chichi:webhook-test {gateway}',function(){
    $registry=app(\App\Services\Gateways\GatewayRegistry::class);
    $id=(string)$this->argument('gateway');$settings=$registry->get($id);
    if(!$settings){$this->error('Gateway is not configured/enabled.');return 1;}
    $body=json_encode(['event'=>'webhook.test','event_id'=>'probe-'.\Illuminate\Support\Str::uuid(),'payload'=>['message'=>'ChiChi signed connectivity test']],JSON_THROW_ON_ERROR);
    $url=rtrim(config('app.url'),'/').'/api/webhooks/'.$id;
    try{
        $response=\Illuminate\Support\Facades\Http::acceptJson()->timeout(10)->withOptions(['allow_redirects'=>false])->withHeaders(['X-Hub-Signature-256'=>'sha256='.hash_hmac('sha256',$body,$settings['secret'])])->withBody($body,'application/json')->post($url);
        $this->info('HTTP '.$response->status().' / '.($response->json('status')==='verified'?'verified':'not verified'));
        return $response->successful()&&$response->json('status')==='verified'?0:1;
    }catch(\Throwable $e){$this->error('Could not reach APP_URL.');return 1;}
})->purpose('Send a synthetic signed webhook to APP_URL without messaging customers');

Artisan::command('chichi:probe-ai',function(){
    $provider=app(\App\Services\Commerce\ModelProvider::class);
    $tool=['type'=>'function','name'=>'probe','description'=>'Return the supplied literal.','strict'=>true,'parameters'=>['type'=>'object','properties'=>['value'=>['type'=>'string']],'required'=>['value'],'additionalProperties'=>false]];
    try{
        [, $call]=\App\Services\Commerce\RuntimeConfiguration::run(fn()=>$provider->next([['role'=>'user','content'=>[['type'=>'input_text','text'=>'Call probe with value ready.']]]],[$tool],30,'Call the probe tool with value ready. Do not return text.'));
        if(($call['name']??null)!=='probe'||json_decode($call['arguments']??'',true)!==['value'=>'ready'])throw new \RuntimeException('Invalid tool response.');
        $this->info('AI provider returned the expected tool call.');return 0;
    }catch(\Throwable $e){$this->error('AI probe failed. Check model, credentials, compatibility and provider logs.');return 1;}
})->purpose('Test live model tool calling with synthetic text only');


Artisan::command('chichi:catalog-sync {source?} {--dry-run}',function(){
    $ids=$this->argument('source')?[$this->argument('source')]:array_keys(array_filter(config('catalog.sources',[]),fn($s)=>is_array($s)&&($s['enabled']??false)===true));
    $failed=false;
    foreach($ids as $id){
        try{$n=app(\App\Services\Catalog\ExternalCatalog::class)->sync($id,$this->option('dry-run'));$this->info($id.': '.$n.' rows');}
        catch(\Throwable $e){$this->error($id.': sync failed ('.class_basename($e).')');$failed=true;}
    }
    return $failed?1:0;
})->purpose('Import a configured external catalog via a bounded HTTP feed or SELECT-only database view');


Artisan::command('chichi:vector-setup',function(){
    app(\App\Services\Catalog\VectorCatalog::class)->setup();
    $this->info('Versioned vector collection ready.');
})->purpose('Create or validate the Qdrant collection');

Artisan::command('chichi:vector-index {--limit=100} {--force}',function(){
    $result=app(\App\Services\Catalog\VectorCatalog::class)->index((int)$this->option('limit'),$this->option('force'));
    $this->table(['Indexed','Skipped','Failed'],[array_values($result)]);
    return $result['failed']?1:0;
})->purpose('Incrementally index approved catalog images or descriptions');

Artisan::command('chichi:catalog-image {sku} {file}',function(){
    $id=DB::table('offerings')->where('sku',$this->argument('sku'))->value('id');
    $file=$this->argument('file');
    if(!$id||!is_file($file)||filesize($file)>5*1024*1024){$this->error('Invalid SKU or image file.');return 1;}
    app(\App\Services\Catalog\VectorCatalog::class)->saveImage((int)$id,file_get_contents($file));
    $this->info('Image saved privately. Run vector-index.');
})->purpose('Attach an operator-approved local image to a catalog SKU');


Artisan::command('chichi:memory-clear {message_id}',function(){
    $m=\App\Models\ChatMessage::find($this->argument('message_id'));
    if(!$m){$this->error('Message not found.');return 1;}
    $lock=\Illuminate\Support\Facades\Cache::lock('chichi:conversation:'.$m->scope,200);
    if(!$lock->get()){$this->error('Conversation busy.');return 1;}
    try{DB::table('conversation_memories')->where('scope',$m->scope)->delete();}finally{$lock->release();}
    $this->info('Persisted memory cleared; retained message history is unchanged.');
})->purpose('Clear persisted memory for the conversation identified by a message ID');


Artisan::command('chichi:operator {username} {role} {--disable}',function(){
    $user=$this->argument('username');$role=$this->argument('role');
    if(!preg_match('/\A[a-z0-9][a-z0-9_.-]{0,63}\z/D',$user)||!in_array($role,['viewer','support','catalog','publisher'],true)||strcasecmp($user,(string)config('chichi.admin.username'))===0){$this->error('Invalid or reserved username/role.');return 1;}
    if($this->option('disable')){DB::table('operators')->where('username',$user)->update(['enabled'=>false,'updated_at'=>now()]);$this->info('Operator disabled.');return;}
    $secret=$this->secret('Password (at least 16 characters)');
    if(!is_string($secret)||strlen($secret)<16||strlen($secret)>72){$this->error('Invalid password length (16–72 bytes).');return 1;}
    DB::table('operators')->updateOrInsert(['username'=>$user],['role'=>$role,'password_hash'=>\Illuminate\Support\Facades\Hash::make($secret),'enabled'=>true,'updated_at'=>now()]);
    $this->info('Operator saved.');
})->purpose('Create, rotate or disable a restricted dashboard operator');


Artisan::command('chichi:capabilities {gateway?}',function(){
    $registry=app(\App\Services\Gateways\GatewayRegistry::class);
    $rows=[];$failed=false;$filter=$this->argument('gateway');
    $connections=$registry->connections();
    if($filter!==null&&!array_key_exists($filter,$connections)){$this->error('Unknown gateway.');return 1;}
    foreach($connections as $id=>$s){
        if($filter!==null&&$filter!==$id)continue;
        try{$registry->validate($s);}catch(\InvalidArgumentException $e){$this->warn($id.': invalid configuration');$s['enabled']=false;$failed=true;}
        foreach(\App\Services\Gateways\GatewayCapabilities::describe($s) as $feature=>$cap)$rows[]=[$id,$feature,$cap['contract'],$cap['enabled']?'yes':'no'];
    }
    $this->info('Configured contract capabilities only. Not a live health or delivery test.');
    $this->table(['Gateway','Capability','Contract','Enabled'],$rows);
    return $failed?1:0;
})->purpose('Inspect per-connection capabilities without exposing credentials');


Artisan::command('chichi:retention-prune',function(){
    $days=(int)config('chichi.retention_days',0);
    if($days<1||$days>3650){$this->info('Retention disabled or invalid.');return 0;}
    $this->info('Erased message rows: '.app(\App\Services\Commerce\ConversationRetention::class)->prune($days));
})->purpose('Erase inactive resolved conversations under the configured retention policy');

Artisan::command('chichi:summarize {message_id}',function(){
    if(!config('chichi.memory_enabled')||!config('chichi.ai_summary_enabled')){$this->error('AI summary is disabled.');return 1;}
    $m=\App\Models\ChatMessage::where('status','!=','erased')->find($this->argument('message_id'));
    if(!$m){$this->error('Message not found.');return 1;}
    \App\Jobs\SummarizeConversation::dispatch($m->scope)->onQueue('chatbot');
    $this->info('Summary queued for this conversation.');
})->purpose('Queue an opt-in AI summary using the selected conversation provider');
