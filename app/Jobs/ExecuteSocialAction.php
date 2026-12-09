<?php
namespace App\Jobs;
use App\Services\Gateways\SocialOperations;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
final class ExecuteSocialAction implements ShouldQueue
{
    use Queueable;
    public int $timeout=45;
    public int $tries=1;
    public function __construct(public string $id){}
    public function handle(SocialOperations $social): void {$social->execute($this->id);}
}
