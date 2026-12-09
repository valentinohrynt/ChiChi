<?php
namespace App\Http\Middleware;
use Closure;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;

final class AdminAccess
{
    public function handle(Request $request,Closure $next): Response
    {
        $user=(string)config('chichi.admin.username');$password=(string)config('chichi.admin.password');
        if($user===''||strlen($password)<16)abort(404);
        if(!hash_equals($user,(string)$request->getUser())||!hash_equals($password,(string)$request->getPassword()))
            return response('Authentication required',401,['WWW-Authenticate'=>'Basic realm="ChiChi"','Cache-Control'=>'no-store']);
        $response=$next($request);
        $response->headers->set('Cache-Control','no-store, private');
        $response->headers->set('X-Content-Type-Options','nosniff');
        $response->headers->set('X-Frame-Options','DENY');
        return $response;
    }
}
