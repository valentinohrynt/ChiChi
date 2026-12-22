package agent

import "testing"

func TestFreeRouterModel(t *testing.T) {
	for _, m := range []string{"vendor/model:free", "vendor/model", "vendor/model:exacto"} {
		if e := (Config{Provider: "openrouter", Key: "test", Model: m}).Validate(); e != nil {
			t.Fatal(m, e)
		}
	}
	for _, m := range []string{"vendor/model:", "vendor/model/a", "vendor/model?query", "openrouter/free", "vendor/model:free:other"} {
		if (Config{Provider: "openrouter", Key: "test", Model: m}).Validate() == nil {
			t.Fatal(m)
		}
	}
}
