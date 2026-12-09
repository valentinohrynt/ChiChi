<?php
namespace App\Services\Gateways;

use App\Models\ChatMessage;
use App\Services\Chatbot\{GowaDeliveryException,DeliveryFailure};
use Illuminate\Http\Client\{PendingRequest,Response};
use Illuminate\Support\Facades\Http;
use Illuminate\Validation\ValidationException;

abstract class EnvelopeAdapter implements GatewayAdapter
{
    protected function envelope(array $event): ?array
    {
        if (($event['event']??null)!=='message') return null;
        $p=$event['payload']??null;
        if (!is_array($p) || ($p['is_from_me']??null)!==false) return null;
        if (($p['recovered']??false)!==false || ($p['source']??null)==='history_recovery' || ($p['is_group']??false)!==false) return null;
        foreach (['image','document','audio','video','interactive_reply','selection','attachments'] as $key) {
            if (!empty($p[$key])) return null;
        }
        if (!is_string($p['body']??null) || trim($p['body'])==='') return null;
        foreach (['id','chat_id','from'] as $key) $this->identifier($p[$key]??null,$key);
        $this->identifier($event['device_id']??null,'device_id');
        if (mb_strlen($p['body'])>2000) throw ValidationException::withMessages(['body'=>'Message too long.']);
        return $p;
    }

    protected function identifier(mixed $id,string $key): string
    {
        if (!is_string($id)||!preg_match('/\A[0-9A-Za-z_.:@-]{1,191}\z/D',$id)) throw ValidationException::withMessages([$key=>'Expected a nonempty string identifier.']);
        return $id;
    }

    protected function request(array $s): PendingRequest
    {
        $request=Http::acceptJson()->connectTimeout(5)->timeout(15)->withOptions(['allow_redirects'=>false]);
        return match($s['auth']??'none'){
            'basic'=>$request->withBasicAuth((string)($s['username']??''),(string)($s['password']??'')),
            'bearer'=>$request->withToken((string)($s['token']??'')),
            'none'=>$request,
        };
    }

    protected function endpoint(array $s,string $path): string
    {
        return rtrim($s['url'],'/').$path;
    }

    protected function confirmed(Response $response,string $idPath,?string $statusPath=null,mixed $expected=null): string
    {
        $id=$response->json($idPath);
        if ($response->status()===200 && is_string($id) && preg_match('/\A[0-9A-Za-z_.:@-]{1,191}\z/D',$id)
            && ($statusPath===null || $response->json($statusPath)===$expected)) return $id;
        $failure=match(true){
            $response->status()===429=>DeliveryFailure::Deferred,
            in_array($response->status(),[400,401,403,404,405,409,413,415,422],true) && empty($id)=>DeliveryFailure::Rejected,
            default=>DeliveryFailure::Unknown,
        };
        throw new GowaDeliveryException($failure);
    }
}
