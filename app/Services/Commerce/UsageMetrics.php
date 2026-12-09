<?php
namespace App\Services\Commerce;
use Illuminate\Support\Facades\{DB,Log};

final class UsageMetrics
{
    public static function record(string $provider,string $model,int $status,int $duration,mixed $input,mixed $output,mixed $cost=null): void
    {
        $number=fn($n)=>is_int($n)&&$n>=0?$n:null;
        try{DB::table('ai_usage')->insert(['provider'=>$provider,'model'=>mb_substr($model,0,191),'http_status'=>$status,'duration_ms'=>max(0,$duration),
            'input_tokens'=>$number($input),'output_tokens'=>$number($output),'cost_usd'=>is_numeric($cost)&&(float)$cost>=0&&(float)$cost<1000000?$cost:null,'created_at'=>now()]);}
        catch(\Throwable $e){Log::warning('AI usage metric unavailable.');}
    }
}
