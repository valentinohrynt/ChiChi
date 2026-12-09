<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void {
        Schema::table('chat_messages',function(Blueprint $t){
            $t->string('gateway_id',64)->default('gowa')->index();
            $t->string('account_id',191)->nullable();
            $t->string('target',191)->nullable();
            $t->string('route_fingerprint',64)->nullable();
        });
    }
    public function down(): void {
        Schema::table('chat_messages',function(Blueprint $t){
            $t->dropIndex(['gateway_id']);
            $t->dropColumn(['gateway_id','account_id','target','route_fingerprint']);
        });
    }
};
