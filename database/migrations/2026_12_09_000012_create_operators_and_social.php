<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {
        Schema::create('operators',function(Blueprint $t){
            $t->string('username',64)->primary();$t->string('password_hash');$t->string('role',24);$t->boolean('enabled')->default(true);$t->timestamps();
        });
        Schema::create('social_comments',function(Blueprint $t){
            $t->id();$t->string('event_key',64)->unique();$t->string('gateway_id',64)->index();$t->string('account_id',191);
            $t->string('remote_id',191);$t->string('post_id',191);$t->text('body');$t->string('route_fingerprint',64);$t->timestamps();
        });
        Schema::create('social_actions',function(Blueprint $t){
            $t->uuid('id')->primary();$t->string('gateway_id',64);$t->string('account_id',191);$t->string('kind',24);
            $t->unsignedBigInteger('comment_id')->nullable();$t->text('body');$t->string('route_fingerprint',64);
            $t->string('status',24)->index();$t->string('external_id',191)->nullable();$t->string('created_by',64);$t->string('approved_by',64)->nullable();$t->timestamps();
        });
    }
    public function down(): void {Schema::dropIfExists('social_actions');Schema::dropIfExists('social_comments');Schema::dropIfExists('operators');}
};
