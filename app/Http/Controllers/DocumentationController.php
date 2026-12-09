<?php
namespace App\Http\Controllers;

use Illuminate\Support\Str;

final class DocumentationController
{
    private const GUIDES=[
        'README'=>'Overview','INSTALLATION'=>'Installation','CONFIGURATION'=>'Configuration',
        'GOWA'=>'GOWA / WhatsApp','GRAMRIFT'=>'GramRift / Instagram','GATEWAYS'=>'Gateway contract',
        'CAPABILITIES'=>'Capability matrix','BUSINESS'=>'Business data','CATALOG'=>'Catalog & visual search',
        'REQUESTS'=>'Checkout & booking','WORKSPACE'=>'Workspace operations','MESSAGING'=>'Messaging & media','MEMORY'=>'Conversation memory',
        'SOCIAL'=>'Social adapters','TENANTS'=>'Tenants & permissions','ARCHITECTURE'=>'Architecture',
        'OPERATIONS'=>'Operations','TROUBLESHOOTING'=>'Troubleshooting',
    ];
    public function show(?string $page=null)
    {
        $slug=$page===null?'README':substr($page,0,-3);
        abort_unless(isset(self::GUIDES[$slug])&&($page===null||$page===$slug.'.md'),404);
        $markdown=file_get_contents(base_path('docs/'.$slug.'.md'));
        abort_unless(is_string($markdown),404);
        $html=Str::markdown($markdown,['html_input'=>'strip','allow_unsafe_links'=>false]);
        // The only source is a committed allowlisted Markdown file. Preserve local guide
        // links and explicitly resolve references to other committed project files.
        $html=preg_replace_callback('~href="([^"]+)"~',function($m){
            $href=html_entity_decode($m[1],ENT_QUOTES|ENT_HTML5,'UTF-8');
            if(preg_match('/\A([A-Z]+)\.md(#[A-Za-z0-9_-]+)?\z/D',$href,$parts)&&isset(self::GUIDES[$parts[1]]))return 'href="/docs/'.$parts[1].'.md'.($parts[2]??'').'"';
            if(preg_match('~\A\.\./([A-Za-z0-9_./-]+)\z~D',$href,$parts)&&!str_contains($parts[1],'..'))return 'href="https://github.com/valentinohrynt/ChiChi/blob/main/'.e($parts[1]).'"';
            return $m[0];
        },$html);
        return response()->view('documentation',['guides'=>self::GUIDES,'slug'=>$slug,'document'=>$html])
            ->header('X-Content-Type-Options','nosniff');
    }
}
