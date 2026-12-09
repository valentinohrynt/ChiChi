<?php
namespace App\Services\Catalog;
use App\Models\ChatMessage;
use App\Services\Gateways\{GatewayRegistry,PhotoSender};
use Illuminate\Support\Facades\DB;

final class RecommendationPhotos
{
    public function plan(ChatMessage $m,array $skus): array
    {
        if(!config('chichi.recommendation_photos'))return [];
        $plans=[];
        foreach(array_slice(array_unique($skus),0,3) as $sku){
            $r=DB::table('offerings')->where('sku',$sku)->where('published',true)->whereNotNull('image_path')->first();
            if($r)$plans[]=['sku'=>$r->sku,'path'=>$r->image_path];
        }
        return $plans;
    }
    // Text is already confirmed. Each image has its own irreversible send boundary.
    public function deliver(ChatMessage $m,GatewayRegistry $registry,array $settings): void
    {
        if(!$m->photo_plan||$m->photo_status!==null||!config('chichi.recommendation_photos')||($settings['outbound_photos']??false)!==true)return;
        $adapter=$registry->adapter($settings);
        if(!$adapter instanceof PhotoSender)return;
        $m->update(['photo_status'=>'sending','photo_receipts'=>[]]);
        $receipts=[];
        try{
            foreach($m->photo_plan as $plan){
                $current=$registry->get($m->gateway_id);
                if(!$current||!hash_equals($registry->fingerprint($settings),$registry->fingerprint($current))||($current['outbound_photos']??false)!==true)break;
                $row=DB::table('offerings')->where('sku',$plan['sku'])->where('published',true)->where('image_path',$plan['path'])->first();
                if(!$row)continue;
                $image=app(VectorCatalog::class)->image($row);
                if(!$image)continue;
                $id=$adapter->sendPhoto($m,$current,$image,$row->sku);
                $receipts[]=['sku'=>$row->sku,'id'=>$id];
                $m->update(['photo_receipts'=>$receipts]);
            }
            $m->update(['photo_status'=>count($receipts)===count($m->photo_plan)?'sent':'partial']);
        }catch(\Throwable $e){$m->update(['photo_status'=>'unknown']);}
    }
}
