package integrations
import("bufio";"bytes";"context";"encoding/json";"errors";"io";"net/http";"mime";"strings")
type mcpSession struct{tool Tool;client *http.Client;version,session string;stdio *stdioProcess}
func newMCP(ctx context.Context,t Tool)(*mcpSession,error){
 s:=&mcpSession{tool:t,client:safeClient(),version:t.Protocol};if s.version==""{s.version="2026-07-28"}
 if strings.HasPrefix(t.Endpoint,"stdio:"){p,e:=openStdio(ctx,t.Endpoint);if e!=nil{return nil,e};s.stdio=p}
 success:=false;defer func(){if !success&&s.stdio!=nil{s.stdio.close()}}()
 if s.version=="2026-07-28"{success=true;return s,nil}
 raw,e:=s.send(ctx,"initialize",map[string]any{"protocolVersion":s.version,"capabilities":map[string]any{},"clientInfo":map[string]string{"name":"ChiChi","version":"1.0"}},false);if e!=nil{return nil,e}
 var out struct{JSONRPC string;ID int;Result *struct{ProtocolVersion string `json:"protocolVersion"`};Error json.RawMessage}
 if json.Unmarshal(raw,&out)!=nil||out.JSONRPC!="2.0"||out.ID!=1||out.Result==nil||out.Result.ProtocolVersion!=s.version||len(out.Error)>0&&string(out.Error)!="null"{return nil,errors.New("unsupported negotiated MCP version")}
 if _,e=s.send(ctx,"notifications/initialized",nil,true);e!=nil{return nil,e};success=true;return s,nil
}
func(s *mcpSession)close(ctx context.Context){
 if s.stdio!=nil{s.stdio.close();return};if s.session==""{return};r,e:=http.NewRequestWithContext(ctx,"DELETE",s.tool.Endpoint,nil);if e!=nil{return};r.Header.Set("MCP-Protocol-Version",s.version);r.Header.Set("Mcp-Session-Id",s.session);if s.tool.Token!=""{r.Header.Set("Authorization","Bearer "+s.tool.Token)};if res,e:=s.client.Do(r);e==nil{res.Body.Close()}
}
func(s *mcpSession)send(ctx context.Context,method string,params map[string]any,notification bool)([]byte,error){
 if params==nil{params=map[string]any{}}
 if s.version=="2026-07-28"{params["_meta"]=map[string]any{"io.modelcontextprotocol/protocolVersion":s.version,"io.modelcontextprotocol/clientInfo":map[string]string{"name":"ChiChi","version":"1.0"}}}
 body:=map[string]any{"jsonrpc":"2.0","method":method,"params":params};if !notification{body["id"]=1}
 raw,e:=json.Marshal(body);if e!=nil{return nil,e};if s.stdio!=nil{return s.stdio.send(raw,notification)};r,e:=http.NewRequestWithContext(ctx,"POST",s.tool.Endpoint,bytes.NewReader(raw));if e!=nil{return nil,e}
 r.Header.Set("Content-Type","application/json");r.Header.Set("Accept","application/json, text/event-stream")
 if method!="initialize"{r.Header.Set("MCP-Protocol-Version",s.version)};if s.session!=""{r.Header.Set("Mcp-Session-Id",s.session)};if s.version=="2026-07-28"{r.Header.Set("Mcp-Method",method);if method=="tools/call"{r.Header.Set("Mcp-Name",s.tool.RemoteTool)}};if s.tool.Token!=""{r.Header.Set("Authorization","Bearer "+s.tool.Token)}
 res,e:=s.client.Do(r);if e!=nil{return nil,errors.New("MCP request failed")};defer res.Body.Close();if res.StatusCode<200||res.StatusCode>=300{return nil,errors.New("MCP request rejected")}
 if method=="initialize"{v:=res.Header.Get("Mcp-Session-Id");if len(v)>256||strings.ContainsAny(v,"\r\n"){return nil,errors.New("invalid MCP session")};s.session=v}
 if notification{if res.StatusCode!=202&&res.StatusCode!=204{return nil,errors.New("MCP notification unconfirmed")};return nil,nil}
 media,_,_:=mime.ParseMediaType(res.Header.Get("Content-Type"));return readMCPResponse(res.Body,media)
}
func readMCPResponse(r io.Reader,media string)([]byte,error){
 if media!="text/event-stream"{raw,e:=io.ReadAll(io.LimitReader(r,65537));if e!=nil||len(raw)>65536{return nil,errors.New("MCP response too large")};return raw,nil}
 scan:=bufio.NewScanner(io.LimitReader(r,262145));scan.Buffer(make([]byte,4096),65536);var data []string;size:=0
 for scan.Scan(){line:=scan.Text();if strings.HasPrefix(line,"data:"){v:=strings.TrimPrefix(line,"data:");v=strings.TrimPrefix(v," ");size+=len(v);if size>65536{return nil,errors.New("MCP event too large")};data=append(data,v)}else if line==""&&len(data)>0{raw:=[]byte(strings.Join(data,"\n"));var msg struct{JSONRPC string;ID json.RawMessage};if json.Unmarshal(raw,&msg)==nil&&msg.JSONRPC=="2.0"&&string(msg.ID)=="1"{return raw,nil};data=nil;size=0}}
 return nil,errors.New("MCP stream ended without response")
}
