<?php
namespace Tests\Feature;

use App\Services\Commerce\RuntimeConfiguration;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Tests\TestCase;

class RuntimeSettingsTest extends TestCase
{
    use RefreshDatabase;
    public function test_runtime_overrides_are_encrypted_revisioned_and_scoped(): void
    {
        config(['commerce.provider'=>'openai','commerce.openai.key'=>'env-secret']);
        $r=RuntimeConfiguration::publicView();
        $this->assertSame('env',$r['revision']);
        RuntimeConfiguration::save($r['revision'],['provider'=>'gemini','gemini_key'=>'runtime-secret','gemini_model'=>'gemini-test']);
        $stored=DB::table('runtime_settings')->first();
        $this->assertStringNotContainsString('runtime-secret',$stored->ciphertext);
        $this->assertArrayNotHasKey('gemini_key',RuntimeConfiguration::publicView()['values']);
        $this->assertSame('gemini',RuntimeConfiguration::run(fn()=>config('commerce.provider')));
        $this->assertSame('runtime-secret',RuntimeConfiguration::run(fn()=>config('services.gemini.key')));
        $this->assertSame('openai',config('commerce.provider'));
        $this->assertNotSame('runtime-secret',config('services.gemini.key'));
        RuntimeConfiguration::rollback($stored->revision);
        $this->assertSame('openai',RuntimeConfiguration::publicView()['values']['provider']);
    }
    public function test_stale_revision_is_rejected(): void
    {
        RuntimeConfiguration::save('env',['business_name'=>'first']);
        $this->expectException(\RuntimeException::class);
        RuntimeConfiguration::save('env',['business_name'=>'second']);
    }
    public function test_dashboard_requires_auth_and_never_renders_keys(): void
    {
        config(['chichi.admin.username'=>'admin','chichi.admin.password'=>'test-password-123456','commerce.provider'=>'openrouter','commerce.openrouter.key'=>'private-key-not-for-browser']);
        $this->get('/admin/settings')->assertStatus(401);
        $headers=['Authorization'=>'Basic '.base64_encode('admin:test-password-123456')];
        $this->get('/admin/settings',$headers)->assertOk()->assertDontSee('private-key-not-for-browser');
        $this->post('/admin/settings',['revision'=>'env','action'=>'save','provider'=>'openrouter','model'=>'vendor/model','effort'=>'low','business_name'=>'New Business','assistant_name'=>'ChiChi','key'=>'new-api-key'],$headers)->assertRedirect('/admin/settings');
        $this->assertSame('New Business',RuntimeConfiguration::publicView()['values']['business_name']);
        $this->get('/admin/settings',$headers)->assertOk()->assertDontSee('new-api-key');
    }
}
