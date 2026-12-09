<?php
namespace App\Services\Catalog;

use Illuminate\Http\Client\{PendingRequest,Response};
use Illuminate\Support\Facades\{Cache,DB,Http};
use RuntimeException;

final class VectorCatalog
{
    public function __construct(private ImageEmbedding $embedding){}
    public function enabled(): bool {return config('catalog.vector.enabled')===true;}
    private function collection(): string
    {
        $prefix=config('catalog.vector.collection');
        if(!is_string($prefix)||!preg_match('/\A[a-zA-Z0-9_-]{1,64}\z/D',$prefix))throw new RuntimeException('Invalid collection prefix.');
        return '/collections/'.$prefix.'_'.substr($this->embedding->version(),0,20);
    }
    private function request(): PendingRequest
    {
        $url=rtrim((string)config('catalog.vector.qdrant_url'),'/');
        $u=parse_url($url);
        if(!$u||!in_array($u['scheme']??null,['http','https'],true)||empty($u['host'])||isset($u['user'])||isset($u['pass'])||isset($u['query'])||isset($u['fragment']))throw new RuntimeException('Invalid Qdrant URL.');
        $r=Http::baseUrl($url)->acceptJson()->withoutRedirecting()->connectTimeout(2)->timeout(5);
        return filled(config('catalog.vector.qdrant_key'))?$r->withHeaders(['api-key'=>config('catalog.vector.qdrant_key')]):$r;
    }
    private function ok(Response $r): Response
    {
        if(!$r->successful()||$r->json('status')!=='ok')throw new RuntimeException('Qdrant request failed.');
        return $r;
    }
    public function setup(): void
    {
        if(!$this->enabled())throw new RuntimeException('Visual retrieval disabled.');
        $r=$this->request()->get($this->collection());
        if($r->status()===404){
            $this->ok($this->request()->put($this->collection(),['vectors'=>['size'=>$this->embedding->dimension(),'distance'=>'Cosine']]));
        }else{
            $v=$this->ok($r)->json('result.config.params.vectors');
            if(($v['size']??null)!==$this->embedding->dimension()||($v['distance']??null)!=='Cosine')throw new RuntimeException('Incompatible vector collection.');
        }
    }
    private function text(object $row): string
    {
        return mb_substr(implode(' | ',[$row->sku,$row->name,$row->category,$row->kind,$row->description??'']),0,1000);
    }
    private function image(object $row): ?array
    {
        if(!$row->image_path)return null;
        // Only content-addressed files managed by the local catalog; never fetch arbitrary URLs.
        if(!preg_match('~\Acatalog/[a-f0-9]{64}\.(?:jpg|png|webp)\z~D',$row->image_path))throw new RuntimeException('Invalid catalog image path.');
        $root=realpath(storage_path('app/private/catalog'));$path=realpath(storage_path('app/private/'.$row->image_path));
        if(!$root||!$path||!str_starts_with($path,$root.DIRECTORY_SEPARATOR)||!is_file($path)||filesize($path)>5*1024*1024)throw new RuntimeException('Catalog image unavailable.');
        $bytes=file_get_contents($path);
        $mime=(new \finfo(FILEINFO_MIME_TYPE))->buffer($bytes);
        $img=@getimagesizefromstring($bytes);
        if(!$img||$img[0]*$img[1]>16000000||$mime!==($img['mime']??null)||!in_array($mime,['image/jpeg','image/png','image/webp'],true))throw new RuntimeException('Invalid catalog image.');
        $expected=pathinfo($path,PATHINFO_FILENAME);
        if(!hash_equals($expected,hash('sha256',$bytes)))throw new RuntimeException('Catalog image checksum mismatch.');
        return ['bytes'=>$bytes,'mime_type'=>$mime];
    }
    private function fingerprint(object $row): string
    {
        return hash('sha256',json_encode([$this->text($row),$row->image_path,$this->embedding->version()],JSON_THROW_ON_ERROR));
    }
    private function pointId(int $id): string
    {
        $h=hash('sha256','chichi-offering:'.$id);
        return substr($h,0,8).'-'.substr($h,8,4).'-4'.substr($h,13,3).'-8'.substr($h,17,3).'-'.substr($h,20,12);
    }
    public function index(int $limit=100,bool $force=false): array
    {
        if(!$this->enabled())throw new RuntimeException('Visual retrieval disabled.');
        $lock=Cache::lock('chichi:vector-index',7200);
        if(!$lock->get())throw new RuntimeException('Indexing already running.');
        $indexed=0;$skipped=0;$failed=0;
        try{
            $this->setup();
            DB::table('offerings')->where('published',true)->orderBy('id')->chunkById(100,function($rows)use(&$indexed,&$skipped,&$failed,$limit,$force){
                foreach($rows as $row){
                    if($indexed+$failed>=max(1,min(100,$limit)))return false;
                    try{
                        $fp=$this->fingerprint($row);
                        $old=DB::table('catalog_vectors')->where('offering_id',$row->id)->first();
                        if(!$force&&$old&&$old->fingerprint===$fp&&$old->version===$this->embedding->version()){$skipped++;continue;}
                        $image=$this->image($row);
                        $vector=$image?$this->embedding->embed($image,false):$this->embedding->embedText($this->text($row),false);
                        $id=$this->pointId((int)$row->id);
                        $this->ok($this->request()->put($this->collection().'/points?wait=true',['points'=>[['id'=>$id,'vector'=>$vector,'payload'=>['offering_id'=>(int)$row->id,'fingerprint'=>$fp,'version'=>$this->embedding->version()]]]]));
                        DB::table('catalog_vectors')->updateOrInsert(['offering_id'=>$row->id],['point_id'=>$id,'fingerprint'=>$fp,'version'=>$this->embedding->version(),'updated_at'=>now(),'created_at'=>now()]);
                        $indexed++;
                    }catch(\Throwable $e){$failed++;\Illuminate\Support\Facades\Log::warning('Catalog vector indexing failed',['offering_id'=>$row->id,'error'=>class_basename($e)]);}
                }
            });
            // Unpublished/deleted points cannot leak even before cleanup: search revalidates current rows.
            $stale=DB::table('catalog_vectors as v')->leftJoin('offerings as o','o.id','=','v.offering_id')->where('v.version',$this->embedding->version())->where(fn($q)=>$q->whereNull('o.id')->orWhere('o.published',false))->limit(500)->get(['v.offering_id','v.point_id']);
            if($stale->isNotEmpty()){
                $this->ok($this->request()->post($this->collection().'/points/delete?wait=true',['points'=>$stale->pluck('point_id')->all()]));
                DB::table('catalog_vectors')->whereIn('offering_id',$stale->pluck('offering_id'))->delete();
            }
            return compact('indexed','skipped','failed');
        }finally{$lock->release();}
    }
    public function search(string $query,?array $media=null): array
    {
        if(!$this->enabled())throw new RuntimeException('Visual retrieval disabled.');
        if($media!==null){
            if(($media['type']??null)!=='input_image')throw new RuntimeException('Image required.');
            $data=$media['image_url']??'';
            if(!is_string($data)||strlen($data)>7*1024*1024||!preg_match('~\Adata:(image/(?:jpeg|png|webp));base64,~',$data,$match))throw new RuntimeException('Invalid image input.');
            $bytes=base64_decode(substr($data,strlen($match[0])),true);
            if(!is_string($bytes))throw new RuntimeException('Invalid image bytes.');
            $vector=$this->embedding->embed(['mime_type'=>$match[1],'bytes'=>$bytes],true,false);
        }else $vector=$this->embedding->embedText($query);
        $r=$this->ok($this->request()->post($this->collection().'/points/query',['query'=>$vector,'limit'=>25,'with_payload'=>true,'with_vector'=>false,'score_threshold'=>max(-1,min(1,(float)config('catalog.vector.min_score',0.35))),'filter'=>['must'=>[['key'=>'version','match'=>['value'=>$this->embedding->version()]]]]]));
        $points=$r->json('result.points');
        if(!is_array($points))throw new RuntimeException('Invalid vector results.');
        $results=[];$seen=[];
        foreach($points as $p){
            $id=$p['payload']['offering_id']??null;
            if(!is_int($id)||isset($seen[$id]))continue;
            $row=DB::table('offerings')->where('id',$id)->where('published',true)->first();
            if(!$row||($p['id']??null)!==$this->pointId($id)||!hash_equals($this->fingerprint($row),(string)($p['payload']['fingerprint']??'')))continue;
            $seen[$id]=true;
            $results[]=array_intersect_key((array)$row,array_flip(['sku','kind','name','category','description','price','currency','stock']));
            if(count($results)>=5)break;
        }
        return $results;
    }
    public function saveImage(int $id,string $bytes): void
    {
        if(strlen($bytes)>5*1024*1024)throw new RuntimeException('Image too large.');
        $mime=(new \finfo(FILEINFO_MIME_TYPE))->buffer($bytes);$img=@getimagesizefromstring($bytes);
        $extension=['image/jpeg'=>'jpg','image/png'=>'png','image/webp'=>'webp'][$mime]??null;
        if(!$extension||!$img||$img[0]*$img[1]>16000000||$mime!==($img['mime']??null))throw new RuntimeException('Unsupported image.');
        $path='catalog/'.hash('sha256',$bytes).'.'.$extension;
        if(!\Illuminate\Support\Facades\Storage::disk('local')->put($path,$bytes))throw new RuntimeException('Image storage failed.');
        DB::table('offerings')->where('id',$id)->update(['image_path'=>$path,'updated_at'=>now()]);
    }
}
