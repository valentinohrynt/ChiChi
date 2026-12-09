<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {Schema::table('chat_messages',function(Blueprint $t){
        $t->string('attachment_id',64)->nullable();$t->text('transcript')->nullable();
    });}
    public function down(): void {Schema::table('chat_messages',fn(Blueprint $t)=>$t->dropColumn(['attachment_id','transcript']));}
};
