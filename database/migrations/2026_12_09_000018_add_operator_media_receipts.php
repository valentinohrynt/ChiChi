<?php
use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;
return new class extends Migration {
    public function up(): void {Schema::table('operator_media',function(Blueprint $t){
        $t->string('receipt',16)->nullable();$t->string('reconciled_by',64)->nullable();$t->timestamp('reconciled_at')->nullable();
    });}
    public function down(): void {Schema::table('operator_media',fn(Blueprint $t)=>$t->dropColumn(['receipt','reconciled_by','reconciled_at']));}
};
