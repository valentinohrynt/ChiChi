<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {
        Schema::create('operator_media',function(Blueprint $t){
            $t->uuid('id')->primary();$t->unsignedBigInteger('message_id')->index();$t->string('scope',64)->index();
            $t->string('kind',16);$t->string('mime',64);$t->string('filename',32);$t->longText('ciphertext')->nullable();
            $t->string('status',24)->index();$t->string('remote_id',191)->nullable();$t->string('actor',64);$t->timestamps();
        });
    }
    public function down(): void {Schema::dropIfExists('operator_media');}
};
