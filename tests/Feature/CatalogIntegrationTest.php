<?php
namespace Tests\Feature;

use App\Services\Catalog\{CatalogImporter,VectorCatalog,ImageEmbedding,ExternalCatalog};
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\{DB,Http,Schema};
use Tests\TestCase;

class CatalogIntegrationTest extends TestCase
{
    use RefreshDatabase;
    private function item(string $sku): array
    {
        return ['sku'=>$sku,'kind'=>'product','name'=>'Approved item '.$sku,'category'=>'Parts','description'=>'Red accessory','price'=>100,'currency'=>'IDR','stock'=>3,'published'=>true];
    }
    public function test_source_snapshot_and_ownership(): void
    {
        $i=app(CatalogImporter::class);
        $i->import(['offerings'=>[$this->item('A'),$this->item('B')]],'erp',true);
        $i->import(['offerings'=>[$this->item('A')]],'erp',true);
        $this->assertDatabaseHas('offerings',['sku'=>'B','published'=>false]);
        $this->assertDatabaseHas('offerings',['sku'=>'A','published'=>true]);
        $this->expectException(\InvalidArgumentException::class);
        $i->import(['offerings'=>[$this->item('A')]],'other');
    }
    public function test_vector_index_and_query_rechecks_current_publication(): void
    {
        config(['catalog.vector.enabled'=>true,'catalog.vector.voyage_key'=>'test','catalog.vector.qdrant_url'=>'http://qdrant.test:6333']);
        app(CatalogImporter::class)->import(['offerings'=>[$this->item('A')]]);
        $points=[];$vector=array_fill(0,1024,0.1);
        Http::preventStrayRequests();
        Http::fake(function($request)use(&$points,$vector){
            if(str_starts_with($request->url(),'https://api.voyageai.com/'))return Http::response(['data'=>[['embedding'=>$vector]]]);
            if(str_contains($request->url(),'/points?wait=true')){
                $points=$request['points'];
                return Http::response(['status'=>'ok']);
            }
            if(str_ends_with($request->url(),'/points/query'))return Http::response(['status'=>'ok','result'=>['points'=>$points]]);
            return Http::response(['status'=>'ok','result'=>['config'=>['params'=>['vectors'=>['size'=>1024,'distance'=>'Cosine']]]]]);
        });
        $service=app(VectorCatalog::class);
        $this->assertSame(['indexed'=>1,'skipped'=>0,'failed'=>0],$service->index());
        $this->assertSame(['indexed'=>0,'skipped'=>1,'failed'=>0],$service->index());
        $this->assertSame(['A'],array_column($service->search('red accessory'),'sku'));
        DB::table('offerings')->where('sku','A')->update(['published'=>false]);
        $this->assertSame([],$service->search('red accessory'));
    }
}
