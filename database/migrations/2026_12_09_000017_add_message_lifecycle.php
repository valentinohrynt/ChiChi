<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {
        Schema::table('chat_messages',function(Blueprint $t){
            $t->string('remote_change',16)->nullable();$t->string('outgoing_change',16)->nullable();
        });
    }
    public function down(): void {Schema::table('chat_messages',fn(Blueprint $t)=>$t->dropColumn(['remote_change','outgoing_change']));}
};
