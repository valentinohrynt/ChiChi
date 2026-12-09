<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {Schema::table('conversation_memories',function(Blueprint $t){$t->text('ai_summary')->nullable();$t->unsignedBigInteger('summary_message_id')->nullable();$t->timestamp('summarized_at')->nullable();});}
    public function down(): void {Schema::table('conversation_memories',fn(Blueprint $t)=>$t->dropColumn(['ai_summary','summary_message_id','summarized_at']));}
};
