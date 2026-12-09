<?php
namespace Tests\Feature;
use App\Models\ChatMessage;
use App\Jobs\DeliverRecommendationPhotos;
use App\Services\Catalog\{RecommendationPhotos,VectorCatalog};
use App\Services\Commerce\{ConversationContext,ConversationMemory};
use App\Services\Gateways\{GatewayRegistry,SocialOperations};
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\{DB,Http,Hash,Queue,Storage};
use Tests\TestCase;

class ExtendedOperationsTest extends TestCase
{
    use RefreshDatabase;
    private function row(array $extra=[]): ChatMessage
    {
        return ChatMessage::create(array_replace(['event_key'=>hash('sha256',uniqid('',true)),'scope'=>'scope-a','gateway_id'=>'wa','device'=>'dev','chat'=>'123@s.whatsapp.net','remote_id'=>uniqid(),'question'=>'Red accessories','status'=>'sent','answer'=>'Here are options.'],$extra));
    }
    public function test_memory_is_scoped_encrypted_and_optional(): void
    {
        config(['chichi.memory_enabled'=>true]);
        $m=$this->row(['preference_snapshot'=>['category'=>'Accessories','min_price'=>10]]);
        $memory=app(ConversationMemory::class);$memory->remember($m);
        $this->assertStringNotContainsString('Accessories',DB::table('conversation_memories')->value('preferences'));
        $this->assertSame('Accessories',$memory->read($this->row())['preferences']['category']);
        $this->assertSame([],$memory->read($this->row(['scope'=>'scope-b'])));
        config(['chichi.memory_enabled'=>false]);
        $this->assertSame([],$memory->read($this->row()));
    }
    public function test_photos_confirm_once_and_resolve_quote(): void
    {
        config(['chichi.enabled'=>true,'chichi.recommendation_photos'=>true,'gateways.connections'=>['wa'=>['type'=>'gowa','enabled'=>true,'url'=>'http://gowa.test','account'=>'acct','device'=>'dev','secret'=>str_repeat('s',32),'outbound_photos'=>true]]]);
        $reg=app(GatewayRegistry::class);
        $sku=DB::table('offerings')->insertGetId(['sku'=>'PHOTO','kind'=>'product','name'=>'Photo item','category'=>'Parts','price'=>100,'currency'=>'IDR','stock'=>2,'published'=>true]);
        $bytes=base64_decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a1ioAAAAASUVORK5CYII=');
        app(VectorCatalog::class)->saveImage($sku,$bytes);
        $m=$this->row(['account_id'=>'acct','route_fingerprint'=>$reg->fingerprint($reg->get('wa'))]);
        $photos=app(RecommendationPhotos::class);
        $m->update(['photo_plan'=>$photos->plan($m,['PHOTO'])]);
        Http::fake(['http://gowa.test/*'=>Http::response(['code'=>'SUCCESS','results'=>['message_id'=>'photo-out']])]);
        $job=new DeliverRecommendationPhotos($m->id);$job->handle($reg,$photos);$job->handle($reg,$photos);
        $this->assertSame('sent',$m->fresh()->photo_status);
        Http::assertSentCount(1);
        $this->assertSame('PHOTO',app(ConversationContext::class)->quoted($this->row(['quoted_id'=>'photo-out','status'=>'pending']))['quoted_sku']);
        $path=DB::table('offerings')->where('id',$sku)->value('image_path');
        Storage::disk('local')->delete($path);
    }
    public function test_restricted_operator_cannot_access_admin_settings(): void
    {
        config(['chichi.admin.username'=>'admin','chichi.admin.password'=>'strong-admin-password']);
        DB::table('operators')->insert(['username'=>'reader','role'=>'viewer','password_hash'=>Hash::make('strong-reader-password'),'enabled'=>true]);
        $h=['Authorization'=>'Basic '.base64_encode('reader:strong-reader-password')];
        $this->get('/admin/messages',$h)->assertOk();
        $this->get('/admin/settings',$h)->assertForbidden();
        $this->post('/admin/catalog',['sku'=>'A'],$h)->assertForbidden();
        DB::table('operators')->where('username','reader')->update(['enabled'=>false]);
        $this->get('/admin/messages',$h)->assertStatus(401);
    }
    public function test_signed_comment_and_approved_social_action_are_scoped_and_idempotent(): void
    {
        config(['chichi.enabled'=>true,'chichi.admin.username'=>'admin','chichi.admin.password'=>'strong-admin-password','gateways.connections'=>['social'=>['type'=>'generic','enabled'=>true,'url'=>'https://social.test','account'=>'acct','secret'=>str_repeat('s',32),'allow_all'=>true,'send_path'=>'/send','id_path'=>'id','social'=>['comments'=>true,'reply_path'=>'/comment/reply','publish_path'=>'/publish']]]]);
        $event=['event'=>'comment','device_id'=>'acct','payload'=>['id'=>'comment-1','post_id'=>'post-1','from'=>'customer','is_from_me'=>false,'body'=>'Question']];
        $body=json_encode($event);
        $headers=['CONTENT_TYPE'=>'application/json','HTTP_ACCEPT'=>'application/json','HTTP_X_HUB_SIGNATURE_256'=>'sha256='.hash_hmac('sha256',$body,str_repeat('s',32))];
        $this->call('POST','/api/webhooks/social',[],[],[],$headers,$body)->assertJson(['status'=>'stored']);
        $this->call('POST','/api/webhooks/social',[],[],[],$headers,$body)->assertJson(['status'=>'duplicate']);
        $s=app(SocialOperations::class);
        $id=$s->create('social','reply','Approved response',DB::table('social_comments')->value('id'),'admin');
        Http::fake(['https://social.test/*'=>Http::response(['status'=>'confirmed','id'=>'reply-1'],201)]);
        $s->execute($id);Http::assertNothingSent();
        Queue::fake();
        $h=['Authorization'=>'Basic '.base64_encode('admin:strong-admin-password')];
        $this->post('/admin/social/'.$id,['action'=>'approve'],$h)->assertRedirect('/admin/social');
        $s->execute($id);$s->execute($id);
        Http::assertSentCount(1);
        Http::assertSent(fn($r)=>$r->hasHeader('Idempotency-Key',$id)&&$r['comment_id']==='comment-1');
        $this->assertDatabaseHas('social_actions',['id'=>$id,'status'=>'sent','external_id'=>'reply-1']);
    }
}
