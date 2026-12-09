<?php
use Illuminate\Support\Facades\Artisan;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Validator;

Artisan::command('chichi:import {file}',function(){
    $raw=file_get_contents($this->argument('file'));
    $data=json_decode($raw,true,32,JSON_THROW_ON_ERROR);
    $validated=Validator::make($data,[
        'offerings'=>'sometimes|array','offerings.*.sku'=>'required|string|max:100','offerings.*.kind'=>'required|in:product,service','offerings.*.name'=>'required|string|max:255','offerings.*.category'=>'required|string|max:255','offerings.*.description'=>'nullable|string|max:2000','offerings.*.price'=>'nullable|numeric|min:0|max:999999999999','offerings.*.currency'=>'required|regex:/^[A-Z]{3}$/','offerings.*.stock'=>'nullable|integer|min:0|max:2147483647','offerings.*.published'=>'required|boolean',
        'knowledge'=>'sometimes|array','knowledge.*.slug'=>'required|string|max:100','knowledge.*.title'=>'required|string|max:255','knowledge.*.body'=>'required|string|max:3000','knowledge.*.published'=>'required|boolean',
    ])->validate();
    DB::transaction(function() use($validated){
        foreach($validated['offerings']??[] as $row) DB::table('offerings')->updateOrInsert(['sku'=>$row['sku']],array_intersect_key($row,array_flip(['kind','name','category','description','price','currency','stock','published']))+['updated_at'=>now()]);
        foreach($validated['knowledge']??[] as $row) DB::table('knowledge_entries')->updateOrInsert(['slug'=>$row['slug']],array_intersect_key($row,array_flip(['title','body','published']))+['updated_at'=>now()]);
    });
    $this->info('Import complete.');
})->purpose('Import reviewed public catalog and business knowledge from JSON');

Artisan::command('chichi:status',function(){
    $this->table(['Gateway','State','Count'],DB::table('chat_messages')->selectRaw('gateway_id, status, count(*) as total')->groupBy('gateway_id','status')->get()->map(fn($r)=>[$r->gateway_id,$r->status,$r->total])->all());
})->purpose('Inspect message delivery states without exposing customer data');
