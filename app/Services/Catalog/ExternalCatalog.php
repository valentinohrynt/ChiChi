<?php
namespace App\Services\Catalog;

use Illuminate\Support\Facades\{Cache,DB,Http};
use InvalidArgumentException;
use RuntimeException;

final class ExternalCatalog
{
    public function sync(string $id,bool $dryRun=false): int
    {
        if(!preg_match('/\A[a-z0-9][a-z0-9_-]{0,63}\z/D',$id))throw new InvalidArgumentException('Invalid source ID.');
        $s=config('catalog.sources',[])[$id]??null;
        if(!is_array($s)||($s['enabled']??false)!==true)throw new InvalidArgumentException('Source disabled or missing.');
        $lock=Cache::lock('chichi:catalog-sync:'.$id,600);
        if(!$lock->get())throw new RuntimeException('Source sync already running.');
        $run=$dryRun?null:DB::table('catalog_sync_runs')->insertGetId(['source_id'=>$id,'status'=>'running','created_at'=>now(),'updated_at'=>now()]);
        try{
            $data=match($s['type']??null){
                'http'=>$this->http($s),
                'database'=>$this->database($s),
                default=>throw new InvalidArgumentException('Unsupported source type.'),
            };
            $importer=app(CatalogImporter::class);
            $validated=$importer->validate($data);
            if(!array_key_exists('offerings',$validated))throw new RuntimeException('Missing offerings.');
            $snapshot=($s['snapshot']??false)===true;
            if($snapshot&&(($data['complete']??false)!==true||empty($validated['offerings'])))throw new RuntimeException('Incomplete or empty snapshot.');
            $count=$dryRun?count($validated['offerings']):$importer->import($validated,$id,$snapshot);
            if($run)DB::table('catalog_sync_runs')->where('id',$run)->update(['status'=>'success','items'=>$count,'updated_at'=>now()]);
            return $count;
        }catch(\Throwable $e){
            if($run)DB::table('catalog_sync_runs')->where('id',$run)->update(['status'=>'failed','updated_at'=>now()]);
            throw $e;
        }finally{$lock->release();}
    }
    private function http(array $s): array
    {
        $url=$s['url']??'';
        $u=is_string($url)?parse_url($url):false;
        if(!$u||!in_array($u['scheme']??null,['https','http'],true)||empty($u['host'])||isset($u['user'])||isset($u['pass'])||isset($u['fragment']))throw new InvalidArgumentException('Invalid source URL.');
        $tmp=tempnam(sys_get_temp_dir(),'chichi-feed-');
        if($tmp===false)throw new RuntimeException('Temporary file unavailable.');
        try{
            $request=Http::acceptJson()->connectTimeout(5)->timeout(60);
            if(filled($s['token']??null))$request=$request->withToken($s['token']);
            $response=$request->withOptions(\App\Services\Chatbot\MediaDownloadLimits::options($tmp,16*1024*1024))->get($url);
            if(!$response->successful())throw new RuntimeException('Catalog source HTTP failure.');
            $size=filesize($tmp);
            if($size===false||$size<1||$size>16*1024*1024)throw new RuntimeException('Invalid catalog response size.');
            $data=json_decode(file_get_contents($tmp),true,32,JSON_THROW_ON_ERROR);
            if(!is_array($data))throw new RuntimeException('Invalid catalog envelope.');
            return $data;
        }finally{@unlink($tmp);}
    }
    private function database(array $s): array
    {
        // Only a dedicated operator-provisioned SELECT-only connection. No model SQL.
        $table=$s['table']??null;$map=$s['columns']??null;
        $required=['sku','kind','name','category','price','currency','stock','published'];
        if(!is_string($table)||!preg_match('/\A[A-Za-z_][A-Za-z0-9_]*\z/D',$table)||!is_array($map)||array_diff($required,array_keys($map))||array_diff(array_keys($map),[...$required,'description']))throw new InvalidArgumentException('Invalid table or column mapping.');
        $select=[];
        foreach($map as $alias=>$column){
            if(!is_string($column)||!preg_match('/\A[A-Za-z_][A-Za-z0-9_]*\z/D',$column))throw new InvalidArgumentException('Invalid source column.');
            $select[]=$column.' as '.$alias;
        }
        if(!config('database.connections.catalog_readonly.host')||!config('database.connections.catalog_readonly.username'))throw new RuntimeException('Dedicated database source is not configured.');
        $rows=DB::connection('catalog_readonly')->table($table)->select($select)->limit(20001)->get();
        if($rows->count()>20000)throw new RuntimeException('Source row limit exceeded; use a curated view or bounded feeds.');
        $items=$rows->map(function($row){
            $r=(array)$row;$r['sku']=(string)$r['sku'];
            if(!in_array($r['published'],[0,1,'0','1',true,false],true))throw new RuntimeException('Invalid publication flag.');
            $r['published']=(bool)$r['published'];return $r;
        })->all();
        return ['offerings'=>$items,'complete'=>true];
    }
}
