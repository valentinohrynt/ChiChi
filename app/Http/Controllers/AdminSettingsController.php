<?php
namespace App\Http\Controllers;

use App\Services\Commerce\{RuntimeConfiguration,OpenRouterProvider,GeminiProvider};
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Validator;

final class AdminSettingsController
{
    public function show()
    {
        return view('settings',RuntimeConfiguration::publicView());
    }
    public function save(Request $request)
    {
        // Never use automatic validation redirects for secret-bearing forms:
        // they can flash plaintext input into the session.
        $v=Validator::make($request->all(),[
            'revision'=>'required|string|max:36','action'=>'required|in:save,reset,rollback',
            'provider'=>'required_if:action,save|in:openai,gemini,openrouter',
            'business_name'=>'required_if:action,save|string|max:160',
            'assistant_name'=>'required_if:action,save|string|max:100',
            'business_description'=>'nullable|string|max:2000',
            'model'=>'required_if:action,save|string|max:200',
            'key'=>'nullable|string|max:4096','effort'=>'required_if:action,save|in:none,minimal,low,medium,high,max,xhigh',
        ]);
        if($v->fails())return response('Invalid settings fields. Reload and check required values.',422);
        $data=$v->validated();
        try{
            if($data['action']==='reset')RuntimeConfiguration::reset($data['revision']);
            elseif($data['action']==='rollback')RuntimeConfiguration::rollback($data['revision']);
            else{
                $p=$data['provider'];
                $valid=match($p){
                    'openrouter'=>OpenRouterProvider::validModel($data['model']),
                    'gemini'=>GeminiProvider::validModel($data['model']),
                    'openai'=>preg_match('/\A[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}\z/D',$data['model'])===1,
                };
                if(!$valid||($p!=='openrouter'&&!in_array($data['effort'],['low','medium','high'],true)))return response('Invalid model ID or reasoning effort for selected provider.',422);
                $values=['provider'=>$p,'business_name'=>$data['business_name'],'assistant_name'=>$data['assistant_name'],'business_description'=>$data['business_description']??'',$p.'_model'=>$data['model'],$p.'_effort'=>$data['effort']];
                if(filled($data['key']??null))$values[$p.'_key']=$data['key'];
                if(!filled($values[$p.'_key']??RuntimeConfiguration::effective()[$p.'_key']))return response('Set an API key for the selected provider.',422);
                RuntimeConfiguration::save($data['revision'],$values);
            }
        }catch(\RuntimeException $e){return response('Settings change could not be applied. Reload and check the runtime configuration.',409);}
        return redirect('/admin/settings');
    }
}
