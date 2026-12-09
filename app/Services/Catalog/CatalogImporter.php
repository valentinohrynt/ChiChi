<?php
namespace App\Services\Catalog;

use Illuminate\Support\Facades\{DB,Validator};
use InvalidArgumentException;

final class CatalogImporter
{
    public function validate(array $data): array
    {
        return Validator::make($data,[
            'offerings'=>'sometimes|array|max:20000',
            'offerings.*.sku'=>'required|string|max:100|distinct:strict',
            'offerings.*.kind'=>'required|in:product,service',
            'offerings.*.name'=>'required|string|max:255','offerings.*.category'=>'required|string|max:255',
            'offerings.*.description'=>'nullable|string|max:2000','offerings.*.price'=>'nullable|numeric|min:0|max:999999999999',
            'offerings.*.currency'=>'required|regex:/^[A-Z]{3}$/','offerings.*.stock'=>'nullable|integer|min:0|max:2147483647',
            'offerings.*.published'=>'required|boolean',
            'knowledge'=>'sometimes|array|max:20000','knowledge.*.slug'=>'required|string|max:100|distinct:strict',
            'knowledge.*.title'=>'required|string|max:255','knowledge.*.body'=>'required|string|max:3000','knowledge.*.published'=>'required|boolean',
        ])->validate();
    }
    public function import(array $data,?string $source=null,bool $snapshot=false): int
    {
        $v=$this->validate($data);
        if($source!==null && !array_key_exists('offerings',$v))throw new InvalidArgumentException('External feed requires offerings.');
        if($source!==null && !empty($v['knowledge']))throw new InvalidArgumentException('External catalog cannot edit knowledge.');
        if($snapshot && ($source===null||empty($v['offerings'])))throw new InvalidArgumentException('Empty or manual snapshot refused.');
        return DB::transaction(function()use($v,$source,$snapshot){
            $seen=[];
            foreach($v['offerings']??[] as $row){
                $sku=$row['sku'];$old=DB::table('offerings')->where('sku',$sku)->lockForUpdate()->first();
                if($old&&$old->source_id!==$source)throw new InvalidArgumentException('SKU belongs to another catalog source.');
                $values=array_intersect_key($row,array_flip(['kind','name','category','description','price','currency','stock','published']))+['updated_at'=>now(),'source_id'=>$source];
                if($old)DB::table('offerings')->where('id',$old->id)->update($values);
                else DB::table('offerings')->insert($values+['sku'=>$sku,'created_at'=>now()]);
                $seen[]=$sku;
            }
            if($snapshot){
                // Bounded batches avoid DB parameter limits; no deletion on incomplete feeds.
                $missing=DB::table('offerings')->where('source_id',$source)->pluck('sku')->diff($seen);
                foreach($missing->chunk(500) as $chunk)DB::table('offerings')->where('source_id',$source)->whereIn('sku',$chunk->values()->all())->update(['published'=>false,'updated_at'=>now()]);
            }
            foreach($v['knowledge']??[] as $row)DB::table('knowledge_entries')->updateOrInsert(['slug'=>$row['slug']],array_intersect_key($row,array_flip(['title','body','published']))+['updated_at'=>now()]);
            return count($seen);
        });
    }
}
