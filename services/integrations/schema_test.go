package integrations
import"testing"
func TestNestedSchema(t *testing.T){schema:=[]byte(`{"type":"object","properties":{"items":{"type":"array","items":{"type":"object","properties":{"sku":{"type":"string"},"quantity":{"type":"integer"}},"required":["sku","quantity"],"additionalProperties":false}}},"required":["items"],"additionalProperties":false}`);if _,e:=schemaArgs(schema,[]byte(`{"items":[{"sku":"A","quantity":2}]}`));e!=nil{t.Fatal(e)};if _,e:=schemaArgs(schema,[]byte(`{"items":[{"sku":"A","quantity":2,"extra":true}]}`));e==nil{t.Fatal("extra field accepted")}}
