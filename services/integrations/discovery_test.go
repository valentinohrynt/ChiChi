package integrations
import"testing"
func TestDiscovery(t *testing.T){raw:=[]byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"stock","inputSchema":{"type":"object","properties":{"sku":{"type":"string"}},"required":["sku"],"additionalProperties":false}},{"name":"unsafe","inputSchema":{"type":"object","properties":{"x":{"type":"string","enum":["a"]}},"required":["x"],"additionalProperties":false}}]}}`);v,_,e:=parseDiscovery(raw);if e!=nil||len(v)!=2||!v[0].Compatible||v[1].Compatible{t.Fatal(v,e)}}
