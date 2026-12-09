<?php
namespace Tests\Feature;

use App\Models\ChatMessage;
use App\Jobs\SendOperatorMedia;
use App\Services\Gateways\{GatewayRegistry,GatewayCapabilities,GramRiftAdapter,MessageLifecycle,OperatorMedia,ReceiptObserver};
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\{DB,Http,Queue};
use Illuminate\Support\Str;
use Tests\TestCase;

final class MessagingCompletionTest extends TestCase
{
    use RefreshDatabase;
    private function setupGateway(): array
    {
        config(['chichi.enabled'=>true,'queue.default'=>'database','queue.connections.database.connection'=>null,'queue.connections.database.after_commit'=>false,
            'gateways.connections'=>['wa'=>['type'=>'gowa','enabled'=>true,'url'=>'http://gowa.test','account'=>'acct','device'=>'dev','secret'=>str_repeat('s',32),'allow_all'=>true,'operator_media'=>true,'operator_preview'=>true,'inbound_video'=>true,'observe_changes'=>true,'observe_receipts'=>true]]]);
        $reg=app(GatewayRegistry::class);
        return [$reg,$reg->get('wa')];
    }
    private function row(GatewayRegistry $reg,array $s,array $extra=[]): ChatMessage
    {
        return ChatMessage::create(array_replace(['event_key'=>hash('sha256',Str::uuid()->toString()),'scope'=>'scope-a','gateway_id'=>'wa','account_id'=>'acct','route_fingerprint'=>$reg->fingerprint($s),'device'=>'dev','chat'=>'123@s.whatsapp.net','sender_id'=>'123@s.whatsapp.net','target'=>'123@s.whatsapp.net','remote_id'=>'incoming-1','question'=>'Hello','status'=>'human_pending'],$extra));
    }
    public function test_manual_media_is_scoped_and_sent_once(): void
    {
        [$reg,$s]=$this->setupGateway();$m=$this->row($reg,$s);
        DB::table('conversation_controls')->insert(['scope'=>$m->scope,'paused'=>true,'updated_at'=>now()]);
        Queue::fake();Http::fake(['http://gowa.test/send/image'=>Http::response(['code'=>'SUCCESS','results'=>['message_id'=>'image-out']])]);
        $file=UploadedFile::fake()->createWithContent('photo.png',base64_decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a1ioAAAAASUVORK5CYII='));
        $id=(string)Str::uuid();$service=app(OperatorMedia::class);
        $service->queue($m,$file,$id,'admin');$service->queue($m,$file,$id,'admin');
        Queue::assertPushed(SendOperatorMedia::class,1);
        $this->assertNotNull(DB::table('operator_media')->where('id',$id)->value('ciphertext'));
        $service->execute($id);$service->execute($id);
        Http::assertSentCount(1);
        $this->assertDatabaseHas('operator_media',['id'=>$id,'status'=>'sent','remote_id'=>'image-out','ciphertext'=>null]);
        $this->assertTrue(app(ReceiptObserver::class)->observe('wa',$s,['event'=>'message.ack','device_id'=>'acct','payload'=>['from'=>'123@s.whatsapp.net','ids'=>['image-out'],'receipt_type'=>'read']],$reg));
        $this->assertDatabaseHas('operator_media',['id'=>$id,'receipt'=>'read']);
    }
    public function test_changes_do_not_enqueue_or_replay_a_message(): void
    {
        [$reg,$s]=$this->setupGateway();$m=$this->row($reg,$s,['status'=>'ready','answer'=>'Stale reply']);
        Queue::fake();
        $event=['event'=>'message.edited','device_id'=>'acct','payload'=>['chat_id'=>$m->chat,'original_message_id'=>$m->remote_id,'is_from_me'=>false,'body'=>'Updated']];
        $observer=app(MessageLifecycle::class);
        $this->assertSame('observed',$observer->observe('wa',$s,$event,$reg));
        $this->assertSame('remote_changed',$m->fresh()->status);
        $this->assertNull($m->fresh()->answer);
        $this->assertSame('duplicate',$observer->observe('wa',$s,$event,$reg));
        $event=['event'=>'message.revoked','device_id'=>'acct','payload'=>['chat_id'=>$m->chat,'revoked_message_id'=>$m->remote_id,'revoked_from_me'=>false]];
        $this->assertSame('observed',$observer->observe('wa',$s,$event,$reg));
        $this->assertSame('deleted',$m->fresh()->remote_change);
        Queue::assertNothingPushed();
    }
    public function test_gramrift_video_requires_opt_in_and_exact_media_id(): void
    {
        $s=['type'=>'gramrift','enabled'=>true,'profile'=>'default','inbound_video'=>true,'operator_preview'=>true];
        $id=str_repeat('a',64);$event=['event'=>'message','device_id'=>'123','payload'=>['schema_version'=>2,'type'=>'video','id'=>'mid.1','chat_id'=>'456','from'=>'789','is_from_me'=>false,'body'=>'','attachments'=>[['type'=>'video','id'=>$id,'download_url'=>'/media/'.$id]]]];
        $adapter=new GramRiftAdapter();
        $this->assertNull($adapter->normalize($event,$s));
        $s['allow_experimental_media']=true;
        $this->assertTrue(GatewayCapabilities::allows($s,'receive_video'));
        $this->assertSame('video',$adapter->normalize($event,$s)->mediaType);
        $event['payload']['attachments'][0]['download_url']='https://evil.test/media/'.$id;
        $this->assertNull($adapter->normalize($event,$s));
    }
    public function test_documentation_has_new_messaging_guide(): void
    {
        $this->get('/docs/MESSAGING.md')->assertOk()->assertSee('Manual attachment delivery');
    }
}
