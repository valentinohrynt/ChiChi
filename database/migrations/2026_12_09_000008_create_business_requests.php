<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void {
        Schema::create('business_requests',function(Blueprint $t){
            $t->uuid('id')->primary();$t->string('scope',64)->index();$t->string('gateway_id',64);
            $t->unsignedBigInteger('review_message_id')->unique();$t->unsignedBigInteger('confirmation_message_id')->nullable()->unique();
            $t->string('kind',20);$t->string('status',24)->index();$t->string('code_hash',64)->index();
            $t->text('details');$t->string('route_fingerprint',64);$t->string('external_id',191)->nullable();
            $t->timestamp('expires_at');$t->timestamps();
        });
        Schema::create('conversation_controls',function(Blueprint $t){
            $t->string('scope',64)->primary();$t->boolean('paused')->default(false);$t->timestamps();
        });
    }
    public function down(): void {
        Schema::dropIfExists('conversation_controls');Schema::dropIfExists('business_requests');
    }
};
