<?php
// Offline, explicit export. Run from the PHP project root with workers stopped.
// php tools/export-legacy.php PRIVATE_ARCHIVE_PATH PRIVATE_KEY_FILE
if(PHP_SAPI!=='cli'||$argc!==3){fwrite(STDERR,"Usage: php tools/export-legacy.php ARCHIVE KEY_FILE\n");exit(1);}
require __DIR__.'/../vendor/autoload.php';
$app=require __DIR__.'/../bootstrap/app.php';
$app->make(\Illuminate\Contracts\Console\Kernel::class)->bootstrap();
use Illuminate\Support\Facades\DB;
use App\Models\ChatMessage;
try{
    if(config('chichi.enabled'))throw new RuntimeException('Disable PHP messaging and stop workers before export.');
    $key=trim(file_get_contents($argv[2]));
    if(!preg_match('/\A[a-f0-9]{64}\z/iD',$key))throw new RuntimeException('Use a private 32-byte hex key file.');
    if(file_exists($argv[1]))throw new RuntimeException('Archive already exists.');
    $tables=['offerings','knowledge_entries','chat_messages'];
    foreach($tables as $table)if(DB::table($table)->count()>20000)throw new RuntimeException('Offline export exceeds 20,000 rows per table; retain database backup.');
    $offerings=DB::table('offerings')->orderBy('id')->get()->map(fn($r)=>[
        'sku'=>$r->sku,'kind'=>$r->kind,'name'=>$r->name,'category'=>$r->category,'description'=>$r->description,
        'price'=>$r->price===null?null:(string)$r->price,'currency'=>$r->currency,'stock'=>$r->stock===null?null:(int)$r->stock,'published'=>(bool)$r->published
    ])->all();
    $knowledge=DB::table('knowledge_entries')->orderBy('id')->get()->map(fn($r)=>['slug'=>$r->slug,'title'=>$r->title,'body'=>$r->body,'published'=>(bool)$r->published])->all();
    $messages=[];
    foreach(ChatMessage::orderBy('id')->cursor() as $m){
        $r=['event_key'=>$m->event_key,'status'=>$m->status,'gateway'=>$m->gateway_id,'created_at'=>$m->created_at->utc()->toIso8601String()];
        if($m->status!=='erased')$r+=['account'=>$m->account_id,'device'=>$m->device,'chat'=>$m->chat,'target'=>$m->target,'sender'=>$m->sender_id,'remote_id'=>$m->remote_id,'text'=>$m->buffered_question??$m->question,'answer'=>$m->answer,'outgoing_id'=>$m->outgoing_id,'quote_id'=>$m->quoted_id,'transcript'=>$m->transcript,'receipt'=>$m->remote_receipt,'remote_change'=>$m->remote_change,'outgoing_change'=>$m->outgoing_change,'media_kind'=>$m->media_type,'attachment_id'=>$m->attachment_id];
        $messages[]=$r;
    }
    // The source DB remains the canonical archive for operational records not
    // safely restorable as live work (requests, social actions, queues and secrets).
    $unresolved=DB::table('chat_messages')->whereIn('status',['pending','ready','sending','human_pending','delivery_unknown'])->count();
    $requests=DB::table('business_requests')->whereIn('status',['draft','processing','unknown','received'])->count();
    $archive=json_encode(['version'=>1,'catalog'=>['offerings'=>$offerings,'knowledge'=>$knowledge],'messages'=>$messages,'unresolved'=>$unresolved,'unresolved_requests'=>$requests],JSON_THROW_ON_ERROR|JSON_UNESCAPED_UNICODE);
    if(strlen($archive)>32*1024*1024)throw new RuntimeException('Archive exceeds 32 MiB.');
    $nonce=random_bytes(12);$tag='';
    $encrypted=openssl_encrypt($archive,'aes-256-gcm',hex2bin($key),OPENSSL_RAW_DATA,$nonce,$tag,'chichi-legacy-v1',16);
    if($encrypted===false)throw new RuntimeException('Encryption failed.');
    $file=fopen($argv[1],'xb');if(!$file)throw new RuntimeException('Archive creation failed.');
    @chmod($argv[1],0600);
    $out="CHICHI1\n".$nonce.$encrypted.$tag;
    if(fwrite($file,$out)!==strlen($out)){fclose($file);@unlink($argv[1]);throw new RuntimeException('Archive write failed.');}
    fclose($file);
    echo "Encrypted export created. Messages: ".count($messages).". Unresolved messages: ".$unresolved.". Unresolved requests: ".$requests.".\n";
    echo "Keep original database and key backup. Do not redirect live traffic until reconciliation is complete.\n";
}catch(\Throwable $e){fwrite(STDERR,"Export failed; check offline state, schema, files and key. No customer data printed.\n");exit(1);}
