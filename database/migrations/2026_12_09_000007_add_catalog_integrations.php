<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {
        Schema::table('offerings',function(Blueprint $t){
            $t->string('source_id',64)->nullable()->index();
            $t->string('image_path',255)->nullable();
        });
        Schema::create('catalog_vectors',function(Blueprint $t){
            $t->unsignedBigInteger('offering_id')->primary();
            $t->string('point_id',36);$t->string('fingerprint',64);$t->string('version',64);
            $t->timestamps();
        });
        Schema::create('catalog_sync_runs',function(Blueprint $t){
            $t->id();$t->string('source_id',64);$t->string('status',20);$t->unsignedInteger('items')->default(0);$t->timestamps();
        });
    }
    public function down(): void {
        Schema::dropIfExists('catalog_sync_runs');Schema::dropIfExists('catalog_vectors');
        Schema::table('offerings',fn(Blueprint $t)=>$t->dropColumn(['source_id','image_path']));
    }
};
