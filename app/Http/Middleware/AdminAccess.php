<?php
namespace App\Http\Middleware;
use Closure;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\{DB,Hash};
use Symfony\Component\HttpFoundation\Response;

final class AdminAccess
{
    public function handle(Request $request,Closure $next): Response
    {
        $user=(string)config('chichi.admin.username');$password=(string)config('chichi.admin.password');
        if($user===''||strlen($password)<16)abort(404);
        $login=(string)$request->getUser();$secret=(string)$request->getPassword();
        $role=null;
        if(hash_equals($user,$login)&&hash_equals($password,$secret))$role='admin';
        elseif($login!==''&&!hash_equals($user,$login)&&strlen($login)<=64&&strlen($secret)<=1024){
            $row=DB::table('operators')->where('username',$login)->where('enabled',true)->first();
            if($row&&hash_equals($row->username,$login)&&Hash::check($secret,$row->password_hash))$role=$row->role;
        }
        if(!$role)return response('Authentication required',401,['WWW-Authenticate'=>'Basic realm="ChiChi"','Cache-Control'=>'no-store']);
        $path=$request->path();$read=in_array($request->method(),['GET','HEAD'],true);
        $allowed=match($role){
            'admin'=>true,
            'viewer'=>$read&&($path==='admin'||$path==='admin/analytics'||$path==='admin/messages'||($read&&$path==='admin/messages/poll')||preg_match('~\Aadmin/messages/\d+(?:/attachment)?\z~D',$path)),
            'support'=>$path==='admin'||$path==='admin/messages'||($read&&$path==='admin/messages/poll')||preg_match('~\Aadmin/messages/\d+(?:/control|/action|/upload|/attachment)?\z~D',$path)||$path==='admin/requests'||preg_match('~\Aadmin/requests/[a-f0-9-]{36}\z~D',$path),
            'catalog'=>$path==='admin'||$path==='admin/catalog'||$path==='admin/knowledge'||preg_match('~\Aadmin/catalog/\d+/image\z~D',$path),
            'publisher'=>$path==='admin'||$path==='admin/social',
            default=>false,
        };
        if(!$allowed)abort(403);
        $request->attributes->set('operator',$login);$request->attributes->set('operator_role',$role);
        $response=$next($request);
        $response->headers->set('Cache-Control','no-store, private');
        $response->headers->set('X-Content-Type-Options','nosniff');
        $response->headers->set('X-Frame-Options','DENY');
        return $response;
    }
}
