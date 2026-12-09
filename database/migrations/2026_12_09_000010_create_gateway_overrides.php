<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {
        Schema::create('gateway_overrides',function(Blueprint $t){
            $t->string('connection_id',64)->primary();$t->longText('ciphertext');$t->string('revision',36);$t->timestamps();
        });
    }
    public function down(): void {Schema::dropIfExists('gateway_overrides');}
};
