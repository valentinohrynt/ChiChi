package integrations
import("strings";"testing")
func TestSSEReply(t *testing.T){v,e:=readMCPResponse(strings.NewReader("event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{}}\n\n"),"text/event-stream");if e!=nil||!strings.Contains(string(v),"\"id\":1"){t.Fatal(string(v),e)}}
