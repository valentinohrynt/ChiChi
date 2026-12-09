<?php
namespace Tests\Feature;

use App\Jobs\ProcessMessage;
use App\Models\ChatMessage;
use App\Services\Gateways\GatewayRegistry;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Queue;
use Tests\TestCase;

class MultiGatewayTest extends TestCase
{
    use RefreshDatabase;
    protected function setUp(): void
    {
        parent::setUp();
        config(['chichi.enabled'=>true,'gateways.connections'=>[
            'wa'=>['enabled'=>true,'type'=>'gowa','url'=>'http://gowa.test','account'=>'101','device'=>'wa-device','secret'=>str_repeat('w',32),'allow_all'=>true],
            'ig'=>['enabled'=>true,'type'=>'gramrift','url'=>'http://gramrift.test','account'=>'101','profile'=>'shop-profile','secret'=>str_repeat('i',32),'auth'=>'bearer','token'=>'fake-token','allow_all'=>true],
            'custom'=>['enabled'=>true,'type'=>'generic','url'=>'https://custom.test','account'=>'101','secret'=>str_repeat('c',32),'allow_all'=>true,'send_path'=>'/send/text','id_path'=>'result.id','status_path'=>'status','status_value'=>'sent','fields'=>['chat'=>'conversation_id','text'=>'text','account'=>'account']],
        ]]);
        Queue::fake();
    }
    private function signed(string $gateway,string $secret,array $event)
    {
        $body=json_encode($event,JSON_THROW_ON_ERROR);
        return $this->call('POST','/api/webhooks/'.$gateway,[],[],[],['CONTENT_TYPE'=>'application/json','HTTP_ACCEPT'=>'application/json','HTTP_X_HUB_SIGNATURE_256'=>'sha256='.hash_hmac('sha256',$body,str_repeat($secret,32))],$body);
    }
    private function event(string $chat='202',string $sender='303'): array
    {
        return ['event'=>'message','device_id'=>'101','session_id'=>'default','payload'=>['id'=>'mid.123','chat_id'=>$chat,'from'=>$sender,'is_from_me'=>false,'body'=>'Hello']];
    }
    public function test_multiple_connections_isolate_history_and_deduplicate(): void
    {
        $e=$this->event();
        $this->signed('ig','i',$e)->assertStatus(202);
        $this->signed('ig','i',$e)->assertJson(['status'=>'duplicate']);
        $this->signed('custom','c',$e)->assertStatus(202);
        $this->signed('wa','w',$this->event('202@s.whatsapp.net','202@s.whatsapp.net'))->assertStatus(202);
        $rows=ChatMessage::all();
        $this->assertCount(3,$rows);
        $this->assertCount(3,$rows->pluck('scope')->unique());
        $this->assertSame('shop-profile',$rows->firstWhere('gateway_id','ig')->device);
        Queue::assertPushed(ProcessMessage::class,3);
    }
    public function test_auth_account_and_outgoing_guards(): void
    {
        $e=$this->event();
        $this->signed('ig','w',$e)->assertStatus(401);
        $e['device_id']='999';
        $this->signed('ig','i',$e)->assertStatus(403);
        $e=$this->event();$e['payload']['is_from_me']=true;
        $this->signed('ig','i',$e)->assertJson(['status'=>'ignored']);
        $e=$this->event();$e['payload']['recovered']=true;
        $this->signed('ig','i',$e)->assertJson(['status'=>'ignored']);
        $this->signed('ig','i',['event'=>'webhook.test'])->assertJson(['status'=>'verified']);
        $this->assertDatabaseCount('chat_messages',0);
        Queue::assertNothingPushed();
    }
    public function test_send_adapters_use_the_correct_request_and_confirmation(): void
    {
        Http::preventStrayRequests();
        Http::fake(['http://gowa.test/*'=>Http::response(['code'=>'SUCCESS','results'=>['message_id'=>'wa-out']]),'http://gramrift.test/*'=>Http::response(['message_id'=>'mid.out']),'https://custom.test/*'=>Http::response(['status'=>'sent','result'=>['id'=>'custom-out']])]);
        $registry=app(GatewayRegistry::class);
        foreach(['wa'=>'wa-out','ig'=>'mid.out','custom'=>'custom-out'] as $key=>$expected){
            $settings=$registry->get($key);
            $m=new ChatMessage(['device'=>'wa-device','chat'=>'202','remote_id'=>'mid.123','answer'=>'Hi','account_id'=>'101']);
            $this->assertSame($expected,$registry->adapter($settings)->sendText($m,$settings));
        }
        Http::assertSent(fn($r)=>$r->url()==='http://gowa.test/send/message'&&$r->hasHeader('X-Device-Id','wa-device')&&$r['phone']==='202');
        Http::assertSent(fn($r)=>$r->url()==='http://gramrift.test/send/message'&&$r->hasHeader('Authorization','Bearer fake-token')&&$r->hasHeader('X-GramRift-Profile','shop-profile')&&$r['chat_id']==='202');
        Http::assertSent(fn($r)=>$r->url()==='https://custom.test/send/text'&&$r['conversation_id']==='202'&&$r['text']==='Hi'&&$r['account']==='101');
    }
    public function test_worker_routes_reply_and_never_retries_uncertain_send(): void
    {
        $e=$this->event();
        $e['payload']['id']='mid.$opaque=123';
        $this->signed('ig','i',$e)->assertStatus(202);
        $message=ChatMessage::firstOrFail();
        $provider=new class implements \App\Services\Commerce\ModelProvider {
            public function next(array $input,array $tools,int $seconds,string $instructions): array {
                $call=['type'=>'function_call','call_id'=>'reply','name'=>'respond','arguments'=>'{"reply":"Hello!"}'];
                return [[$call],$call];
            }
        };
        $agent=new \App\Services\Commerce\ConversationAgent($provider,new \App\Services\Commerce\BusinessCatalog());
        Http::preventStrayRequests();
        Http::fake(['http://gramrift.test/*'=>Http::response(['error'=>'uncertain'],502)]);
        $registry=app(GatewayRegistry::class);
        $job=new ProcessMessage($message->id);
        $job->handle($agent,$registry);
        $this->assertSame('delivery_unknown',$message->fresh()->status);
        $job->handle($agent,$registry);
        Http::assertSentCount(1);
        Http::assertSent(fn($r)=>$r->url()==='http://gramrift.test/send/message'&&$r['reply_to_message_id']==='mid.$opaque=123');
    }
    public function test_worker_blocks_delivery_to_reconfigured_endpoint(): void
    {
        $this->signed('ig','i',$this->event())->assertStatus(202);
        $message=ChatMessage::firstOrFail();
        config(['gateways.connections.ig.url'=>'https://different.test']);
        Http::fake();
        $agent=app(\App\Services\Commerce\ConversationAgent::class);
        (new ProcessMessage($message->id))->handle($agent,app(GatewayRegistry::class));
        $this->assertSame('gateway_unavailable',$message->fresh()->status);
        Http::assertNothingSent();
    }
    public function test_async_acknowledgement_is_not_a_confirmed_delivery(): void
    {
        Http::fake(['*'=>Http::response(['message_id'=>'ack'],202)]);
        $r=app(GatewayRegistry::class);$s=$r->get('ig');
        $this->expectException(\App\Services\Gateways\GatewayDeliveryException::class);
        $r->adapter($s)->sendText(new ChatMessage(['chat'=>'202','remote_id'=>'mid.123','answer'=>'Hi']),$s);
    }
}
