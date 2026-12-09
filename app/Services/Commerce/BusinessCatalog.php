<?php
namespace App\Services\Commerce;

use Illuminate\Support\Facades\DB;

final class BusinessCatalog
{
    public function search(string $query): array
    {
        $q=DB::table('offerings')->where('published',true);
        if (trim($query)!=='') {
            $term='%'.trim($query).'%';
            $q->where(fn($b)=>$b->where('name','like',$term)->orWhere('category','like',$term)->orWhere('sku','like',$term)->orWhere('description','like',$term));
        }
        return $q->orderBy('name')->limit(5)->get(['sku','kind','name','category','description','price','currency','stock'])->map(fn($r)=>(array)$r)->all();
    }

    public function knowledge(string $query): array
    {
        $term='%'.trim($query).'%';
        return DB::table('knowledge_entries')->where('published',true)->where(fn($q)=>$q->where('title','like',$term)->orWhere('body','like',$term))->orderBy('title')->limit(3)->get(['title','body'])->map(fn($r)=>(array)$r)->all();
    }

    public function overview(): array
    {
        return DB::table('offerings')->where('published',true)->distinct()->orderBy('category')->limit(10)->pluck('category')->all();
    }

    public function renderOfferings(array $rows): string
    {
        if (!$rows) return 'No matching published products or services were found.';
        return implode("\n\n",array_map(function($r) {
            $price=$r['price']===null ? 'Price: ask for a quote' : 'Price: '.$r['currency'].' '.number_format((float)$r['price'],2,'.',',');
            $stock=$r['stock']===null ? 'Availability: not specified' : 'Stock: '.$r['stock'];
            return $r['name'].' ('.$r['sku'].")\n".$r['category']."\n".$price."\n".$stock.($r['description'] ? "\n".$r['description'] : '');
        },$rows));
    }
}
