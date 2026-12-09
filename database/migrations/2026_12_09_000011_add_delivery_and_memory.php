<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {
        Schema::table('chat_messages',function(Blueprint $t){
            $t->text('photo_plan')->nullable();$t->text('photo_receipts')->nullable();
            $t->string('photo_status',24)->nullable();
            $t->text('preference_snapshot')->nullable();
        });
        Schema::create('conversation_memories',function(Blueprint $t){
            $t->string('scope',64)->primary();$t->text('preferences')->nullable();
            $t->text('summary')->nullable();$t->unsignedBigInteger('last_message_id')->default(0);$t->timestamps();
        });
    }
    public function down(): void {
        Schema::dropIfExists('conversation_memories');
        Schema::table('chat_messages',fn(Blueprint $t)=>$t->dropColumn(['photo_plan','photo_receipts','photo_status','preference_snapshot']));
    }
};
