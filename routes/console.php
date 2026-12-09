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
