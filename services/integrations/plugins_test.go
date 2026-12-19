package integrations

import (
	"strings"
	"testing"
)

func TestPluginManifestValidationRejectsExecutableOrSecretConfig(t *testing.T) {
	valid := `{"id":"stock_example","name":"Stock lookup","version":"1.0.0","description":"Read-only stock lookup","license":"Example","tools":[{"id":"example_stock","kind":"get","description":"Read stock by SKU","endpoint":"https://example.com/stock","parameters":[{"name":"sku","type":"string","description":"Exact SKU"}],"output":["stock"]}]}`
	manifest, err := ParsePlugin(valid)
	if err != nil || manifest.ID != "stock_example" || len(manifest.Tools) != 1 {
		t.Fatalf("valid plugin manifest rejected: %v %#v", err, manifest)
	}
	invalid := []string{
		strings.Replace(valid, `"kind":"get"`, `"kind":"get","enabled":true`, 1),
		strings.Replace(valid, `"kind":"get"`, `"kind":"get","token":"secret-token"`, 1),
		strings.Replace(valid, `"kind":"get"`, `"kind":"catalog_query"`, 1),
		strings.Replace(valid, `"https://example.com/stock"`, `"stdio:local://server"`, 1),
		strings.Replace(valid, `"version":"1.0.0"`, `"version":"1.0.0","unexpected":"field"`, 1),
		strings.Replace(valid, `"id":"stock_example"`, `"id":"Bad ID"`, 1),
	}
	for i, raw := range invalid {
		if _, err := ParsePlugin(raw); err == nil {
			t.Fatalf("invalid plugin manifest %d accepted", i)
		}
	}
	unknownField := strings.Replace(valid, `"name":"Stock lookup"`, `"name":"Stock lookup","extra":true`, 1)
	if _, err := ParsePlugin(unknownField); err == nil {
		t.Fatal("unknown manifest field accepted")
	}
}
