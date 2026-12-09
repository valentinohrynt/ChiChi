<?php
namespace Tests\Feature;

use App\Models\ChatMessage;
use App\Services\Commerce\BusinessRequests;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\{DB,Http};
use Tests\TestCase;

class BusinessRequestsTest extends TestCase
{
    use RefreshDatabase;
    private function row(string $scope='test-scope'): ChatMessage
    {
        return ChatMessage::create(['event_key'=>hash('sha256',uniqid('',true)),'scope'=>$scope,'gateway_id'=>'gowa','device'=>'dev','chat'=>'123@s.whatsapp.net','remote_id'=>uniqid(),'question'=>'Test','status'=>'pending']);
    }
    private function draft(string $kind='checkout',?string $slot=null): array
    {
        DB::table('offerings')->insert(['sku'=>'A','kind'=>$kind==='booking'?'service':'product','name'=>'Approved item','category'=>'Test','price'=>125,'currency'=>'IDR','stock'=>10,'published'=>true]);
        $m=$this->row();$service=app(BusinessRequests::class);
        $answer=$service->prepare($m,$kind,[['sku'=>'A','quantity'=>2]],$slot);
        preg_match('/CONFIRM ([A-F0-9]{12})/',$answer,$match);
        return [$m,$answer,$match[1]];
    }
    public function test_confirmation_requires_delivered_review_and_scope_and_is_idempotent(): void
    {
        config(['transactions.enabled'=>true,'transactions.mode'=>'local']);
        [$m,$answer,$code]=$this->draft();
        $s=app(BusinessRequests::class);
        $this->assertStringContainsString('250.00',$answer);
        $this->assertStringContainsString('Review not delivered',$s->apply($this->row(),['CONFIRM',$code]));
        $m->update(['answer'=>$answer,'status'=>'sent']);
        $this->assertStringContainsString('No matching request',$s->apply($this->row('other'),['CONFIRM',$code]));
        $confirmation=$this->row();
        $this->assertStringContainsString('received for business review',$s->apply($confirmation,['CONFIRM',$code]));
        $this->assertStringContainsString('received for business review',$s->apply($this->row(),['CONFIRM',$code]));
        $this->assertDatabaseCount('business_requests',1);
        $this->assertDatabaseHas('business_requests',['status'=>'received','confirmation_message_id'=>$confirmation->id]);
        $this->assertStringNotContainsString($code,DB::table('business_requests')->value('details'));
    }
    public function test_price_change_invalidates_review(): void
    {
        config(['transactions.enabled'=>true]);
        [$m,$answer,$code]=$this->draft();
        $m->update(['answer'=>$answer,'status'=>'sent']);
        DB::table('offerings')->where('sku','A')->update(['price'=>130]);
        $this->assertStringContainsString('Catalog changed',app(BusinessRequests::class)->apply($this->row(),['CONFIRM',$code]));
        $this->assertDatabaseHas('business_requests',['status'=>'changed']);
    }
    public function test_http_confirmation_requires_explicit_business_reference(): void
    {
        config(['transactions.enabled'=>true,'transactions.mode'=>'http','transactions.url'=>'https://erp.test/requests']);
        [$m,$answer,$code]=$this->draft('booking',now()->addDay()->format('Y-m-d\TH:i:sP'));
        $m->update(['answer'=>$answer,'status'=>'sent']);
        Http::fake(['https://erp.test/*'=>Http::response(['status'=>'confirmed','request_id'=>'booking-123'],201)]);
        $receipt=app(BusinessRequests::class)->apply($this->row(),['CONFIRM',$code]);
        $this->assertStringContainsString('confirmed by the business system',$receipt);
        $this->assertStringContainsString('booking-123',$receipt);
        $this->assertDatabaseHas('business_requests',['status'=>'confirmed','external_id'=>'booking-123']);
    }
    public function test_http_booking_unknown_is_not_replayed(): void
    {
        config(['transactions.enabled'=>true,'transactions.mode'=>'http','transactions.url'=>'https://erp.test/requests','transactions.token'=>'token']);
        [$m,$answer,$code]=$this->draft('booking',now()->addDay()->format('Y-m-d\TH:i:sP'));
        $m->update(['answer'=>$answer,'status'=>'sent']);
        Http::fake(['https://erp.test/*'=>Http::response(['error'=>'timeout'],502)]);
        $s=app(BusinessRequests::class);
        $this->assertStringContainsString('outcome uncertain',$s->apply($this->row(),['CONFIRM',$code]));
        $this->assertStringContainsString('outcome uncertain',$s->apply($this->row(),['CONFIRM',$code]));
        Http::assertSentCount(1);
        Http::assertSent(fn($r)=>$r->hasHeader('Idempotency-Key',DB::table('business_requests')->value('id'))&&$r['kind']==='booking');
    }
}
