<?php
namespace Tests\Feature;

use App\Models\ChatMessage;
use App\Services\Catalog\RecommendationPhotos;
use App\Services\Commerce\ConversationAgent;
use App\Services\Gateways\{GatewayCapabilities,GatewayRegistry,GramRiftAdapter,SocialOperations};
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\{DB,Http,Queue};
use Tests\TestCase;

final class GatewayCapabilitiesTest extends TestCase
{
    use RefreshDatabase;

    private function ig(array $extra=[]): array
    {
        return array_replace(['type'=>'gramrift','enabled'=>true,'url'=>'http://ig.test','account'=>'123','secret'=>str_repeat('s',32),'auth'=>'bearer','token'=>'key','outbound_photos'=>true],$extra);
    }
    public function test_native_gateway_capability_cannot_be_fabricated_by_flags(): void
    {
        config(['chichi.recommendation_photos'=>true]);
        $s=$this->ig(['inbound_media'=>true,'social'=>['comments'=>true,'publish_path'=>'/publish','reply_path'=>'/reply'],'media_download_path'=>'/download']);
        $caps=GatewayCapabilities::describe($s);
        $this->assertSame(['contract'=>'native','enabled'=>true],$caps['send_text']);
        $this->assertSame(['contract'=>'experimental','enabled'=>false],$caps['send_image']);
        $this->assertSame(['contract'=>'upstream_only','enabled'=>false],$caps['send_audio']);
        $this->assertSame(['contract'=>'experimental','enabled'=>false],$caps['receive_image']);
        foreach(['receive_pdf','receive_comment','reply_comment','publish_text','publish_story','publish_reels'] as $name)$this->assertSame(['contract'=>'unsupported','enabled'=>false],$caps[$name]);
        $this->assertTrue(GatewayCapabilities::allows($this->ig(['allow_experimental_media'=>true]),'send_image'));
        $this->assertFalse(GatewayCapabilities::allows($this->ig(['enabled'=>false,'allow_experimental_media'=>true]),'send_image'));
        config(['chichi.recommendation_photos'=>false]);
        $this->assertFalse(GatewayCapabilities::allows($this->ig(['allow_experimental_media'=>true]),'send_image'));
    }
    public function test_photo_adapter_blocks_without_opt_in_without_http(): void
    {
        config(['chichi.recommendation_photos'=>true]);
        Http::fake(['http://ig.test/*'=>Http::response(['message_id'=>'mid.photo'])]);
        $m=new ChatMessage(['chat'=>'456','target'=>'456']);
        try{(new GramRiftAdapter())->sendPhoto($m,$this->ig(),['bytes'=>'synthetic','mime_type'=>'image/png'],'Photo');$this->fail('Expected rejection');}
        catch(\RuntimeException $e){$this->assertSame('Photo capability disabled.',$e->getMessage());}
        Http::assertNothingSent();
        $this->assertSame('mid.photo',(new GramRiftAdapter())->sendPhoto($m,$this->ig(['allow_experimental_media'=>true]),['bytes'=>'synthetic','mime_type'=>'image/png'],'Photo'));
        Http::assertSentCount(1);
    }
    public function test_text_vector_tool_does_not_offer_image_argument_without_image(): void
    {
        $text=collect(ConversationAgent::definitions(true,true,false))->firstWhere('name','find_similar_offerings');
        $image=collect(ConversationAgent::definitions(true,true,true))->firstWhere('name','find_similar_offerings');
        $this->assertSame(['query'],$text['parameters']['required']);
        $this->assertSame(['query','use_image'],$image['parameters']['required']);
        $this->assertArrayNotHasKey('use_image',(array)$text['parameters']['properties']);
        $this->assertNotNull(collect(ConversationAgent::definitions(true,true,false))->firstWhere('name','prepare_business_request'));
    }
    public function test_gramrift_text_and_generic_social_capabilities_are_independent(): void
    {
        config(['chichi.enabled'=>true,'chichi.admin.username'=>'admin','chichi.admin.password'=>'strong-admin-password','gateways.connections'=>[
            'ig'=>$this->ig(),
            'publisher'=>['type'=>'generic','enabled'=>true,'url'=>'https://social.test','account'=>'acct','secret'=>str_repeat('t',32),'send_path'=>'/send','id_path'=>'id','social'=>['publish_path'=>'/publish']]
        ]]);
        $reg=app(GatewayRegistry::class);
        $this->assertTrue(GatewayCapabilities::allows($reg->get('publisher'),'publish_text'));
        $this->assertFalse(GatewayCapabilities::allows($reg->get('publisher'),'reply_comment'));
        $this->assertFalse(GatewayCapabilities::allows($reg->get('ig'),'publish_text'));
        $h=['Authorization'=>'Basic '.base64_encode('admin:strong-admin-password')];
        $this->get('/admin/social',$h)->assertOk()->assertSee('Publish text')->assertDontSee('Reply to comment')->assertDontSee('<option>ig</option>',false);
        $this->get('/admin/gateways',$h)->assertOk()->assertSee('send_image: experimental')->assertSee('publish_story: unsupported');
        $this->post('/admin/social',['gateway'=>'ig','kind'=>'publish','body'=>'Blocked'],$h)->assertStatus(422);
        $this->assertDatabaseCount('social_actions',0);
        $this->artisan('chichi:capabilities ig')->expectsOutputToContain('Not a live health')->assertSuccessful();
    }
}
