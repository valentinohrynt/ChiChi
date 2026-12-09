<?php
namespace Tests\Feature;

use App\Models\ChatMessage;
use App\Services\Commerce\{BusinessCatalog,ConversationContext,ConversationAgent,ModelProvider};
use App\Services\Gateways\GowaAdapter;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\{DB,Http,Queue};
use Tests\TestCase;

class ConversationParityTest extends TestCase
{
    use RefreshDatabase;

    private function row(array $fields=[]): ChatMessage
    {
        static $id=0;
        $id++;
        return ChatMessage::create(array_replace(['event_key'=>hash('sha256',(string)$id),'scope'=>'scope-a','gateway_id'=>'wa','device'=>'dev','chat'=>'123@s.whatsapp.net','remote_id'=>'m'.$id,'question'=>'Hello','status'=>'pending'], $fields));
    }
    public function test_burst_preserves_originals_and_excludes_quoted_messages(): void
    {
        config(['chichi.debounce_seconds'=>2]);
        $first=$this->row(['question'=>'Hello']);
        $second=$this->row(['question'=>'Need a service']);
        $third=$this->row(['question'=>'This one','quoted_id'=>'ref']);
        app(ConversationContext::class)->collect($first);
        $this->assertSame("Hello\nNeed a service",$first->fresh()->buffered_question);
        $this->assertSame('Hello',$first->fresh()->question);
        $this->assertSame('merged',$second->fresh()->status);
        $this->assertSame($first->id,(int)$second->fresh()->merged_into_id);
        $this->assertSame('pending',$third->fresh()->status);
    }
    public function test_quote_resolution_and_history_are_scoped(): void
    {
        config(['chichi.session_minutes'=>30]);
        $this->row(['status'=>'sent','answer'=>'Private other account','outgoing_id'=>'foreign','scope'=>'scope-b']);
        $old=$this->row(['status'=>'sent','answer'=>'Older scoped reply','outgoing_id'=>'old','created_at'=>now()->subHours(2)]);
        $this->row(['status'=>'sent','answer'=>'Recent reply','outgoing_id'=>'new']);
        $current=$this->row(['quoted_id'=>'foreign']);
        $ctx=app(ConversationContext::class);
        $this->assertSame(['resolved'=>false],$ctx->quoted($current));
        $this->assertCount(1,$ctx->history($current));
        $current->update(['quoted_id'=>'old']);
        $this->assertSame('Older scoped reply',$ctx->quoted($current)['assistant']);
    }
    public function test_recovery_only_enqueues_stale_ready(): void
    {
        config(['chichi.enabled'=>true,'chichi.recover_ready'=>true]);
        Queue::fake();
        $ready=$this->row(['status'=>'ready','answer'=>'Saved','updated_at'=>now()->subMinutes(6)]);
        $this->row(['status'=>'sending','updated_at'=>now()->subMinutes(6)]);
        $this->row(['status'=>'delivery_unknown','updated_at'=>now()->subMinutes(6)]);
        $this->row(['status'=>'ready','updated_at'=>now()]);
        $this->artisan('chichi:recover-ready')->assertSuccessful();
        Queue::assertPushed(\App\Jobs\ProcessMessage::class,1);
        Queue::assertPushed(\App\Jobs\ProcessMessage::class,fn($job)=>$job->messageId===$ready->id);
    }
    public function test_structured_catalog_does_not_cross_currency_or_publish_boundary(): void
    {
        foreach([['A','IDR',100,true],['B','USD',100,true],['C','IDR',100,false],['D','IDR',2000,true]] as [$sku,$currency,$price,$published]){
            DB::table('offerings')->insert(['sku'=>$sku,'kind'=>'product','name'=>$sku,'category'=>'Parts','price'=>$price,'currency'=>$currency,'stock'=>2,'published'=>$published]);
        }
        $criteria=['category'=>'Parts','kind'=>'product','currency'=>'IDR','min_price'=>null,'max_price'=>500,'in_stock'=>true,'sort'=>'price_asc','offset'=>0];
        $this->assertSame(['A'],array_column(app(BusinessCatalog::class)->filter($criteria),'sku'));
        $this->assertSame(['count'=>1],app(BusinessCatalog::class)->filter($criteria,true));
        $provider=new class($criteria) implements ModelProvider {
            private int $step=0;
            public function __construct(private array $criteria){}
            public function next(array $input,array $tools,int $seconds,string $instructions): array {
                $this->step++;
                $call=['type'=>'function_call','call_id'=>'c'.$this->step,'name'=>$this->step===1?'filter_offerings':'finish','arguments'=>json_encode($this->step===1?$this->criteria:['ids'=>['result_1']])];
                return [[$call],$call];
            }
        };
        $answer=(new ConversationAgent($provider,new BusinessCatalog()))->run('Products under IDR 500');
        $this->assertStringContainsString('IDR 100.00',$answer);
        $this->assertStringNotContainsString('USD',$answer);
    }
    public function test_gowa_media_is_opt_in_and_unsafe_paths_are_rejected(): void
    {
        $adapter=new GowaAdapter();
        $event=['event'=>'message','device_id'=>'device','payload'=>['id'=>'m1','chat_id'=>'123@s.whatsapp.net','from'=>'123@s.whatsapp.net','is_from_me'=>false,'image'=>['mime_type'=>'image/png']]];
        $this->assertNull($adapter->normalize($event,[]));
        $this->assertSame('image',$adapter->normalize($event,['type'=>'gowa','enabled'=>true,'inbound_media'=>true])->mediaType);
        $this->assertNull($adapter->normalize($event,['type'=>'gowa','enabled'=>false,'inbound_media'=>true]));
        Http::fake(['*'=>Http::response(['code'=>'SUCCESS','results'=>['file_url'=>'http://evil.test/statics/media/../secret']])]);
        $m=$this->row(['media_type'=>'image']);
        $this->assertNull($adapter->media($m,['type'=>'gowa','enabled'=>true,'inbound_media'=>true,'url'=>'http://gowa.test']));
        Http::assertSentCount(1);
    }
}
