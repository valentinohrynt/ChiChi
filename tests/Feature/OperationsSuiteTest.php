<?php
namespace Tests\Feature;

use App\Models\ChatMessage;
use App\Services\Commerce\ConversationAgent;
use App\Services\Gateways\{GatewayRegistry,GatewayConfiguration};
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\{DB,Queue,Http};
use Tests\TestCase;

class OperationsSuiteTest extends TestCase
{
    use RefreshDatabase;
    private function authHeaders(): array
    {
        config(['chichi.admin.username'=>'admin','chichi.admin.password'=>'strong-password-test']);
        return ['Authorization'=>'Basic '.base64_encode('admin:strong-password-test')];
    }
    public function test_gateway_override_is_encrypted_and_not_rendered(): void
    {
        $h=$this->authHeaders();
        $data=['type'=>'generic','enabled'=>true,'url'=>'https://custom.test','account'=>'acct','secret'=>str_repeat('s',32),'auth'=>'bearer','token'=>'private-bearer-key','send_path'=>'/send','id_path'=>'id'];
        $this->post('/admin/gateways',['id'=>'new-gw','revision'=>'env','action'=>'save','definition'=>json_encode($data)],$h)->assertRedirect('/admin/gateways');
        $this->get('/admin/gateways',$h)->assertOk()->assertDontSee('private-bearer-key');
        $this->assertStringNotContainsString('private-bearer-key',DB::table('gateway_overrides')->value('ciphertext'));
        $this->assertSame('private-bearer-key',app(GatewayRegistry::class)->get('new-gw')['token']);
        app(GatewayConfiguration::class)->reset('new-gw',app(GatewayConfiguration::class)->revision('new-gw'));
        $this->assertNull(app(GatewayRegistry::class)->get('new-gw'));
    }
    public function test_operator_can_manage_catalog_and_knowledge(): void
    {
        $h=$this->authHeaders();
        $this->post('/admin/catalog',['sku'=>'MANUAL','kind'=>'product','name'=>'Public item','category'=>'Parts','price'=>'50','currency'=>'IDR','stock'=>'2','published'=>'1'],$h)->assertRedirect('/admin/catalog');
        $this->get('/admin/catalog',$h)->assertOk()->assertSee('MANUAL');
        $this->post('/admin/knowledge',['slug'=>'hours','title'=>'Hours','body'=>'Approved hours','published'=>'1'],$h)->assertRedirect('/admin/knowledge');
        $this->get('/admin/knowledge',$h)->assertOk()->assertSee('Hours');
    }
    public function test_human_takeover_holds_and_manual_reply_uses_original_gateway(): void
    {
        $h=$this->authHeaders();
        config(['chichi.enabled'=>true,'gateways.connections'=>['wa'=>['type'=>'gowa','enabled'=>true,'url'=>'http://gowa.test','account'=>'acct','device'=>'device','secret'=>str_repeat('s',32)]]]);
        $registry=app(GatewayRegistry::class);
        $m=ChatMessage::create(['event_key'=>hash('sha256','manual'),'scope'=>'scope','gateway_id'=>'wa','account_id'=>'acct','route_fingerprint'=>$registry->fingerprint($registry->get('wa')),'device'=>'device','chat'=>'123@s.whatsapp.net','remote_id'=>'m1','question'=>'Help','status'=>'pending']);
        Queue::fake();
        $this->post('/admin/messages/'.$m->id.'/control',['action'=>'pause'],$h)->assertRedirect();
        $job=new \App\Jobs\ProcessMessage($m->id);
        $job->handle(app(ConversationAgent::class),$registry);
        $this->assertSame('human_pending',$m->fresh()->status);
        $this->post('/admin/messages/'.$m->id.'/control',['action'=>'reply','message'=>'Staff response'],$h)->assertRedirect();
        Http::fake(['http://gowa.test/*'=>Http::response(['code'=>'SUCCESS','results'=>['message_id'=>'out']])]);
        $job->handle(app(ConversationAgent::class),$registry);
        $this->assertSame('sent',$m->fresh()->status);
        Http::assertSent(fn($r)=>$r['message']==='Staff response'&&$r['phone']==='123@s.whatsapp.net');
    }
}
