<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {
        Schema::create('ai_usage',function(Blueprint $t){
            $t->id();$t->string('provider',32);$t->string('model',191);$t->unsignedInteger('http_status');$t->unsignedInteger('duration_ms');
            $t->unsignedBigInteger('input_tokens')->nullable();$t->unsignedBigInteger('output_tokens')->nullable();
            $t->decimal('cost_usd',18,8)->nullable();$t->timestamp('created_at')->index();
        });
        Schema::table('chat_messages',function(Blueprint $t){$t->string('remote_receipt',20)->nullable();$t->index(['gateway_id','account_id','outgoing_id'],'messages_receipt_lookup');});
    }
    public function down(): void {
        Schema::table('chat_messages',function(Blueprint $t){$t->dropIndex('messages_receipt_lookup');$t->dropColumn('remote_receipt');});
        Schema::dropIfExists('ai_usage');
    }
};
