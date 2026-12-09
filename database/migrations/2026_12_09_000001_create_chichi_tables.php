<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void {
        Schema::create('offerings', function (Blueprint $t) {
            $t->id(); $t->string('sku',100)->unique(); $t->string('kind',20);
            $t->string('name'); $t->string('category')->index(); $t->text('description')->nullable();
            $t->decimal('price',18,2)->nullable(); $t->string('currency',3)->default('IDR');
            $t->integer('stock')->nullable(); $t->boolean('published')->default(false); $t->timestamps();
        });
        Schema::create('knowledge_entries', function (Blueprint $t) {
            $t->id(); $t->string('slug',100)->unique(); $t->string('title'); $t->text('body');
            $t->boolean('published')->default(false); $t->timestamps();
        });
        Schema::create('chat_messages', function (Blueprint $t) {
            $t->id(); $t->string('event_key',64)->unique(); $t->string('scope',64)->index();
            $t->string('device',191); $t->string('chat',191); $t->string('remote_id',191);
            $t->text('question'); $t->text('answer')->nullable(); $t->string('status',32)->index();
            $t->string('outgoing_id',191)->nullable(); $t->timestamps();
            $t->index(['scope','id']);
        });
    }
    public function down(): void {
        Schema::dropIfExists('chat_messages'); Schema::dropIfExists('knowledge_entries'); Schema::dropIfExists('offerings');
    }
};
