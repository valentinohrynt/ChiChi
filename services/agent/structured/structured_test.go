package structured

import (
	"errors"
	"strings"
	"testing"
)

func TestStructuredValidation(t *testing.T) {
	raw := []byte(`{
		"type":"object",
		"properties":{
			"intent":{"type":"string","enum":["buy","support"]},
			"confidence":{"type":"number","minimum":0,"maximum":1},
			"items":{"type":"array","minItems":1,"maxItems":3,"items":{"$ref":"#/$defs/item"}},
			"note":{"type":["string","null"],"maxLength":20}
		},
		"required":["intent","confidence","items"],
		"additionalProperties":false,
		"$defs":{"item":{"type":"object","properties":{"sku":{"type":"string","pattern":"^[A-Z0-9-]+$"},"qty":{"type":"integer","minimum":1}},"required":["sku","qty"],"additionalProperties":false}}
	}`)
	schema, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	good := []byte(`{"intent":"buy","confidence":0.9,"items":[{"sku":"PART-1","qty":2}],"note":null}`)
	if _, err := schema.Validate(good); err != nil {
		t.Fatal(err)
	}
	invalid := []string{
		`{"intent":"other","confidence":0.9,"items":[{"sku":"PART-1","qty":2}]}`,
		`{"intent":"buy","confidence":1.2,"items":[{"sku":"PART-1","qty":2}]}`,
		`{"intent":"buy","confidence":0.5,"items":[{"sku":"bad sku","qty":2}]}`,
		`{"intent":"buy","confidence":0.5,"items":[{"sku":"A","qty":1.5}]}`,
		`{"intent":"buy","confidence":0.5,"items":[]}`,
		`{"intent":"buy","confidence":0.5,"items":[{"sku":"A","qty":1}],"extra":true}`,
		`{"intent":"buy","confidence":0.5,"items":[{"sku":"A","qty":1}],"note":"` + strings.Repeat("x", 21) + `"}`,
		`{"intent":"buy","confidence":0.5,"items":[{"sku":"A","qty":1}]} trailing`,
		`{"intent":"buy"}`,
	}
	for i, data := range invalid {
		_, err := schema.Validate([]byte(data))
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("case %d: expected validation error, got %v", i, err)
		}
	}
}

func TestVersionedSchemaAndRejectUnsupportedKeywords(t *testing.T) {
	schema, err := ParseVersioned([]byte(`{"version":"v2","schema":{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}}`))
	if err != nil || schema.Version != "v2" {
		t.Fatalf("versioned parse: %v %q", err, schema.Version)
	}
	if _, err := schema.Validate([]byte(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse([]byte(`{"type":"object","format":"email","patternProperties":{"^x":{"type":"string"}}}`)); err != nil {
		// Both format metadata and patternProperties are supported.
		t.Fatal(err)
	}
	if _, err := Parse([]byte(`{"type":"object","remoteRef":"https://evil"}`)); err == nil {
		t.Fatal("unknown keyword accepted")
	}
	if _, err := Parse([]byte(`{"$ref":"https://example.com/schema"}`)); err == nil {
		t.Fatal("remote ref accepted")
	}
}

func TestCombinatorsAndTypeUnion(t *testing.T) {
	schema, err := Parse([]byte(`{"oneOf":[{"type":"string","minLength":2},{"type":"integer","multipleOf":5}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, valid := range []string{`"ab"`, `"long"`, `10`, `-5`} {
		if _, err := schema.Validate([]byte(valid)); err != nil {
			t.Fatalf("%s rejected: %v", valid, err)
		}
	}
	for _, invalid := range []string{`"a"`, `3`, `true`} {
		if _, err := schema.Validate([]byte(invalid)); err == nil {
			t.Fatalf("%s accepted", invalid)
		}
	}
}
