<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {
        Schema::table('chat_messages',function(Blueprint $t){
            $t->string('sender_id',191)->nullable();
            $t->string('quoted_id',191)->nullable();
            $t->text('buffered_question')->nullable();
            $t->unsignedBigInteger('merged_into_id')->nullable();
        });
    }
    public function down(): void {
        Schema::table('chat_messages',fn(Blueprint $t)=>$t->dropColumn(['sender_id','quoted_id','buffered_question','merged_into_id']));
    }
};
