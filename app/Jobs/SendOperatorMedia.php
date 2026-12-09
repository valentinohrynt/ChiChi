<?php
namespace App\Jobs;
use App\Services\Gateways\OperatorMedia;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\DB;
final class SendOperatorMedia implements ShouldQueue
{
    use Queueable;
    public int $timeout=60;
    public int $tries=4;
    public array $backoff=[15,30,60];
    public function __construct(public string $id){}
    public function handle(OperatorMedia $media): void {$media->execute($this->id);}
    public function failed(?\Throwable $e): void {
        DB::table('operator_media')->where('id',$this->id)->where('status','queued')->update(['status'=>'rejected','ciphertext'=>null,'updated_at'=>now()]);
        DB::table('operator_media')->where('id',$this->id)->where('status','sending')->update(['status'=>'unknown','ciphertext'=>null,'updated_at'=>now()]);
    }
}
