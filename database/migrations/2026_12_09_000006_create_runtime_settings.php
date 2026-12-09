<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\{DB,Schema};

return new class extends Migration {
    public function up(): void {
        Schema::create('runtime_settings',function(Blueprint $t){
            $t->unsignedInteger('id')->primary();$t->string('revision',36);$t->longText('ciphertext')->nullable();
            $t->longText('previous_ciphertext')->nullable();$t->boolean('has_previous')->default(false);$t->timestamps();
        });
        DB::table('runtime_settings')->insert(['id'=>1,'revision'=>'env','created_at'=>now(),'updated_at'=>now()]);
    }
    public function down(): void {Schema::dropIfExists('runtime_settings');}
};
