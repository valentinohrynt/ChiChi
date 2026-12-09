<?php
namespace Tests\Feature;

use App\Jobs\ProcessMessage;
use App\Models\ChatMessage;
use App\Services\Commerce\{ConversationAgent,BusinessCatalog,ModelProvider};
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Queue;
use Tests\TestCase;

class ChiChiTest extends TestCase
{
    use RefreshDatabase;

    public function test_signed_webhook_is_queued_once(): void
    {
        config(['chichi.enabled'=>true,'chichi.allowed'=>['123456789'],'chatbot.gowa.webhook_secret'=>str_repeat('x',32)]);
        Queue::fake();
        $body=json_encode(['event'=>'message','device_id'=>'sandbox','payload'=>['id'=>'event1','from'=>'123456789@s.whatsapp.net','chat_id'=>'123456789@s.whatsapp.net','is_from_me'=>false,'body'=>'Hello']],JSON_THROW_ON_ERROR);
        $headers=['Content-Type'=>'application/json','Accept'=>'application/json','X-Hub-Signature-256'=>'sha256='.hash_hmac('sha256',$body,str_repeat('x',32))];
        $this->call('POST','/api/webhooks/gowa',[],[],[],['CONTENT_TYPE'=>'application/json','HTTP_ACCEPT'=>'application/json','HTTP_X_HUB_SIGNATURE_256'=>$headers['X-Hub-Signature-256']],$body)->assertStatus(202);
        $this->call('POST','/api/webhooks/gowa',[],[],[],['CONTENT_TYPE'=>'application/json','HTTP_ACCEPT'=>'application/json','HTTP_X_HUB_SIGNATURE_256'=>$headers['X-Hub-Signature-256']],$body)->assertJson(['status'=>'duplicate']);
        Queue::assertPushed(ProcessMessage::class,1);
        $this->assertDatabaseCount('chat_messages',1);
        $this->assertNotSame('Hello',DB::table('chat_messages')->value('question'));
        $this->assertSame('Hello',ChatMessage::first()->question);
    }

    public function test_unsigned_webhook_is_rejected(): void
    {
        config(['chatbot.gowa.webhook_secret'=>str_repeat('x',32)]);
        $this->postJson('/api/webhooks/gowa',['event'=>'message'])->assertStatus(401);
    }

    public function test_agent_selects_verified_public_catalog_data(): void
    {
        foreach([['PUB','Public service',true],['PRIVATE','Hidden service',false]] as [$sku,$name,$published]){
            DB::table('offerings')->insert(['sku'=>$sku,'kind'=>'service','name'=>$name,'category'=>'Services','price'=>100000,'currency'=>'IDR','published'=>$published]);
        }
        $provider=new class implements ModelProvider {
            private int $step=0;
            public function next(array $input,array $tools,int $seconds,string $instructions): array {
                $this->step++;
                $call=['type'=>'function_call','call_id'=>'call_'.$this->step,'name'=>$this->step===1?'search_offerings':'finish','arguments'=>$this->step===1?'{"query":"service"}':'{"ids":["result_1"]}'];
                return [[$call],$call];
            }
        };
        $answer=(new ConversationAgent($provider,new BusinessCatalog()))->run('What services are offered?');
        $this->assertStringContainsString('Public service',$answer);
        $this->assertStringContainsString('IDR 100,000.00',$answer);
        $this->assertStringNotContainsString('Hidden service',$answer);
    }

    public function test_dashboard_is_disabled_without_credentials(): void
    {
        $this->get('/admin')->assertNotFound();
    }
}
