package integrations

import(
 "bytes"
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "regexp"
 "sort"
 "strings"
 "time"
 "go.laravel.com/cache"
 "go.laravel.com/crypt"
 "go.laravel.com/db"
)
var IDPattern=regexp.MustCompile("^[a-z][a-z0-9_]{0,47}$")
var fieldPattern=regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]{0,63}$")
type Parameter struct{Name string `json:"name"`;Type string `json:"type"`;Description string `json:"description"`}
type Tool struct{
 Revision string `json:"-"`;ID string `json:"id"`;Description string `json:"description"`;Kind string `json:"kind"`;Endpoint string `json:"endpoint"`;Token string `json:"token,omitempty"`;HasToken bool `json:"has_token,omitempty"`;ClearToken bool `json:"clear_token,omitempty"`;Parameters []Parameter `json:"parameters"`;InputSchema json.RawMessage `json:"input_schema,omitempty"`;Output []string `json:"output"`;RemoteTool string `json:"remote_tool"`;Protocol string `json:"protocol,omitempty"`;OAuth *OAuthConfig `json:"oauth,omitempty"`;SourceID string `json:"source_id"`;Enabled bool `json:"enabled"`
}
type Row struct{ID string `json:"id"`;Revision string `json:"revision"`;Ciphertext string `json:"-"`;Enabled bool `json:"enabled"`}
type Entry struct{Row;Tool Tool `json:"tool"`}
type Scope struct{EventKey,Scope,AgentID,Revision string}
func NewID()(string,error){b:=make([]byte,16);if _,e:=rand.Read(b);e!=nil{return "",e};return hex.EncodeToString(b),nil}
func Digest(s string)string{h:=sha256.Sum256([]byte(s));return hex.EncodeToString(h[:])}
func(t Tool) Validate()error{
 if !IDPattern.MatchString(t.ID)||strings.TrimSpace(t.Description)==""||len(t.Description)>700||len(t.Token)>4096||len(t.Parameters)>10||len(t.Output)>12{return errors.New("invalid tool configuration")}
 if t.Kind!="get"&&t.Kind!="post_approval"&&t.Kind!="mcp_approval"&&t.Kind!="catalog_query"{return errors.New("unsupported tool kind")}
 if t.Kind=="mcp_approval"&&strings.HasPrefix(t.Endpoint,"stdio:"){if t.Token!=""||t.OAuth!=nil||t.Protocol!="2025-11-25"||!fieldPattern.MatchString(t.RemoteTool){return errors.New("invalid stdio MCP tool")};if _,e:=stdioConfig(t.Endpoint);e!=nil{return e}}else if t.Kind=="catalog_query"{if t.SourceID==""||len(t.SourceID)>64||t.Endpoint!=""||t.Token!=""||len(t.Parameters)!=1||t.Parameters[0].Name!="sku"||t.Parameters[0].Type!="string"{return errors.New("catalog query requires approved source and string sku")}}else{
  u,e:=url.Parse(t.Endpoint);if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||u.Port()!=""&&u.Port()!="443"||len(t.Endpoint)>2048{return errors.New("fixed HTTPS endpoint required")}
  if t.Kind=="mcp_approval"&&(!fieldPattern.MatchString(t.RemoteTool)||(t.Protocol!=""&&t.Protocol!="2026-07-28"&&t.Protocol!="2025-11-25")){return errors.New("invalid MCP tool name")}
 }
 if t.OAuth!=nil{if t.Kind=="catalog_query"||t.Token!=""{return errors.New("OAuth cannot be combined with catalog or static bearer token")};if e:=t.OAuth.Validate();e!=nil{return e}}
 if len(t.InputSchema)>0{if t.Kind!="mcp_approval"&&t.Kind!="post_approval"{return errors.New("nested schemas only for approved actions")};if len(t.Parameters)>0{return errors.New("choose typed parameters or a nested schema")};if _,e:=schemaMap(t.InputSchema);e!=nil{return e}}
 seen:=map[string]bool{};for _,p:=range t.Parameters{if !fieldPattern.MatchString(p.Name)||seen[p.Name]||len(p.Description)>300||(p.Type!="string"&&p.Type!="integer"&&p.Type!="boolean"){return errors.New("invalid tool parameter")};seen[p.Name]=true}
 seen=map[string]bool{};for _,s:=range t.Output{if !fieldPattern.MatchString(s)||seen[s]{return errors.New("invalid response field")};seen[s]=true}
 if t.Kind=="get"&&len(t.Output)==0{return errors.New("GET requires explicit public response field allowlist")}
 return nil
}
func(t Tool) Schema()map[string]any{if len(t.InputSchema)>0{v,_:=schemaMap(t.InputSchema);return v};props:=map[string]any{};required:=[]string{};for _,p:=range t.Parameters{props[p.Name]=map[string]any{"type":p.Type,"description":p.Description};required=append(required,p.Name)};return map[string]any{"type":"object","properties":props,"required":required,"additionalProperties":false}}
func(t Tool) Args(raw json.RawMessage)(map[string]any,error){
 if len(raw)>8192||len(bytes.TrimSpace(raw))==0||bytes.TrimSpace(raw)[0]!='{'{return nil,errors.New("invalid tool arguments")}
 if len(t.InputSchema)>0{return schemaArgs(t.InputSchema,raw)}
 var a map[string]json.RawMessage;if json.Unmarshal(raw,&a)!=nil||len(a)!=len(t.Parameters){return nil,errors.New("unexpected tool arguments")};out:=map[string]any{}
 for _,p:=range t.Parameters{v,ok:=a[p.Name];if !ok||string(v)=="null"{return nil,errors.New("missing parameter")};switch p.Type{case "string":var s string;if json.Unmarshal(v,&s)!=nil||len(s)>1000{return nil,errors.New("invalid string parameter")};out[p.Name]=s;case "integer":var n int64;if json.Unmarshal(v,&n)!=nil||n>1000000000||n< -1000000000{return nil,errors.New("invalid integer")};out[p.Name]=n;case "boolean":var b bool;if json.Unmarshal(v,&b)!=nil{return nil,errors.New("invalid boolean")};out[p.Name]=b;default:return nil,errors.New("unknown parameter")}}
 return out,nil
}
func get(ctx context.Context,id string)(Entry,error){var out Entry;if !IDPattern.MatchString(id){return out,errors.New("invalid tool")};rows,e:=db.Select[Row](ctx,"select id,revision,ciphertext,enabled from chichi_custom_tools where id=?",id);if e!=nil{return out,e};if len(rows)!=1{return out,errors.New("tool not found")};out.Row=rows[0];raw,e:=crypt.DecryptString(ctx,out.Ciphertext);if e!=nil{return out,e};e=json.Unmarshal([]byte(raw),&out.Tool);return out,e}
func Entries(ctx context.Context)([]Entry,error){rows,e:=db.Select[Row](ctx,"select id,revision,ciphertext,enabled from chichi_custom_tools order by id limit 64");if e!=nil{return nil,e};out:=[]Entry{};for _,r:=range rows{var t Tool;raw,e:=crypt.DecryptString(ctx,r.Ciphertext);if e!=nil{return nil,e};if e=json.Unmarshal([]byte(raw),&t);e!=nil{return nil,e};t.HasToken=t.Token!="";t.Token="";if t.OAuth!=nil{t.OAuth.HasSecret=t.OAuth.ClientSecret!="";t.OAuth.ClientSecret=""};out=append(out,Entry{r,t})};return out,nil}
func Save(ctx context.Context,t Tool,rev string)error{
 acquired,e:=cache.Lock("chichi:custom-tools",15*time.Second).Run(ctx,func(ctx context.Context)error{
  rows,e:=db.Select[Row](ctx,"select id,revision,ciphertext,enabled from chichi_custom_tools where id=?",t.ID);if e!=nil{return e}
  if len(rows)>0{if rows[0].Revision!=rev{return errors.New("stale tool revision")};old,e:=get(ctx,t.ID);if e!=nil{return e};if t.OAuth==nil&&!t.ClearToken&&t.Token==""&&old.Tool.Endpoint==t.Endpoint&&old.Tool.Kind==t.Kind{t.Token=old.Tool.Token};if t.OAuth!=nil&&old.Tool.OAuth!=nil&&t.OAuth.sameClient(*old.Tool.OAuth)&&!t.OAuth.ClearSecret&&t.OAuth.ClientSecret==""&&old.Tool.Endpoint==t.Endpoint{t.OAuth.ClientSecret=old.Tool.OAuth.ClientSecret}}else{if rev!=""{return errors.New("stale tool revision")};n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_custom_tools");if e!=nil{return e};if n>=64{return errors.New("tool limit reached")}}
  t.HasToken=false;t.ClearToken=false;if t.OAuth!=nil{t.OAuth.HasSecret=false;t.OAuth.ClearSecret=false};if e=t.Validate();e!=nil{return e};raw,e:=json.Marshal(t);if e!=nil{return e};sealed,e:=crypt.EncryptString(ctx,string(raw));if e!=nil{return e};next,e:=NewID();if e!=nil{return e};now:=time.Now().UTC()
  if len(rows)==0{_,e=db.Exec(ctx,"insert into chichi_custom_tools (id,revision,ciphertext,enabled,created_at,updated_at) values (?,?,?,?,?,?)",t.ID,next,sealed,t.Enabled,now,now);return e}
  r,e:=db.Exec(ctx,"update chichi_custom_tools set revision=?,ciphertext=?,enabled=?,updated_at=? where id=? and revision=?",next,sealed,t.Enabled,now,t.ID,rev);if e!=nil{return e};n,e:=r.RowsAffected();if e!=nil||n!=1{return errors.New("stale tool revision")};return nil
 });if e!=nil{return e};if !acquired{return errors.New("tool registry busy")};return nil
}
func Assigned(ctx context.Context,ids []string,allowApproval bool)([]Tool,error){if len(ids)==0{return nil,nil};if len(ids)>12{return nil,errors.New("too many tools")};out:=[]Tool{};for _,id:=range ids{v,e:=get(ctx,id);if e!=nil{return nil,e};if !v.Enabled||!v.Tool.Enabled||(!allowApproval&&v.Tool.Kind!="get"&&v.Tool.Kind!="catalog_query"){continue};if e=v.Tool.Validate();e!=nil{return nil,e};v.Tool.Token="";v.Tool.OAuth=nil;v.Tool.Revision=v.Revision;out=append(out,v.Tool)};return out,nil}
func publicIP(ip net.IP)bool{a,ok:=netip.AddrFromSlice(ip);if !ok{return false};a=a.Unmap();if !a.IsGlobalUnicast()||a.IsPrivate()||a.IsLoopback()||a.IsLinkLocalUnicast(){return false};for _,p:=range []string{"100.64.0.0/10","192.0.0.0/24","192.0.2.0/24","198.18.0.0/15","198.51.100.0/24","203.0.113.0/24","240.0.0.0/4","2001:db8::/32","64:ff9b::/96","64:ff9b:1::/48","2002::/16","2001::/32"}{if netip.MustParsePrefix(p).Contains(a){return false}};return true}
func safeClient()*http.Client{
 tr:=&http.Transport{DialContext:func(ctx context.Context,network,addr string)(net.Conn,error){host,port,e:=net.SplitHostPort(addr);if e!=nil||port!="443"{return nil,errors.New("endpoint port denied")};ips,e:=net.DefaultResolver.LookupIPAddr(ctx,host);if e!=nil||len(ips)==0{return nil,errors.New("endpoint resolution failed")};for _,v:=range ips{if !publicIP(v.IP){return nil,errors.New("nonpublic endpoint denied")}};d:=net.Dialer{Timeout:4*time.Second};return d.DialContext(ctx,network,net.JoinHostPort(ips[0].IP.String(),port))},TLSHandshakeTimeout:4*time.Second,DisableKeepAlives:true}
 return &http.Client{Transport:tr,Timeout:10*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return errors.New("redirect denied")}}
}
func request(ctx context.Context,t Tool,method string,args map[string]any,body any)([]byte,error){
 u,e:=url.Parse(t.Endpoint);if e!=nil{return nil,e};var reader io.Reader
 if method=="GET"{q:=u.Query();for k,v:=range args{q.Set(k,fmt.Sprint(v))};u.RawQuery=q.Encode()}else{raw,e:=json.Marshal(body);if e!=nil{return nil,e};reader=bytes.NewReader(raw)}
 r,e:=http.NewRequestWithContext(ctx,method,u.String(),reader);if e!=nil{return nil,e};r.Header.Set("Accept","application/json");if t.Kind=="mcp_approval"{r.Header.Set("Accept","application/json, text/event-stream");r.Header.Set("MCP-Protocol-Version","2026-07-28");if b,ok:=body.(map[string]any);ok{if m,ok:=b["method"].(string);ok{r.Header.Set("Mcp-Method",m);if m=="tools/call"{r.Header.Set("Mcp-Name",t.RemoteTool)}}}};if method!="GET"{r.Header.Set("Content-Type","application/json")};if t.Token!=""{r.Header.Set("Authorization","Bearer "+t.Token)}
 res,e:=safeClient().Do(r);if e!=nil{return nil,errors.New("external request failed")};defer res.Body.Close();raw,e:=io.ReadAll(io.LimitReader(res.Body,65537));if e!=nil||len(raw)>65536||res.StatusCode<200||res.StatusCode>=300{return nil,errors.New("external response unconfirmed")};return raw,nil
}
func project(raw []byte,fields []string)(string,error){
 var obj map[string]json.RawMessage;if json.Unmarshal(raw,&obj)!=nil{return "",errors.New("response must be JSON object")};out:=map[string]any{}
 for _,f:=range fields{v,ok:=obj[f];if !ok{continue};var scalar any;if json.Unmarshal(v,&scalar)!=nil{return "",errors.New("invalid response")};switch x:=scalar.(type){case string:if len(x)>1500{return "",errors.New("field too large")};out[f]=x;case float64,bool,nil:out[f]=x;default:return "",errors.New("only public scalar response fields supported")}}
 if len(out)==0{return "",errors.New("no approved output fields")};b,e:=json.Marshal(out);if len(b)>6000{return "",errors.New("result too large")};return string(b),e
}
type catalogRow struct{SKU,Name,Description,Currency string;PriceMinor,Stock *int64}
func catalogQuery(ctx context.Context,t Tool,args map[string]any)(string,error){
 rows,e:=db.Select[catalogRow](ctx,"select sku,name,description,currency,price_minor,stock from chichi_offerings where published=? and source_id=? and sku=? limit 1",true,t.SourceID,args["sku"]);if e!=nil{return "",e};if len(rows)==0{return "No matching published offering.",nil};b,e:=json.Marshal(rows[0]);if len(b)>6000{return "",errors.New("catalog result too large")};return string(b),e
}
func Execute(ctx context.Context,id string,raw json.RawMessage,scope Scope,allowApproval bool)(result string,err error){
 started:=time.Now();state:="failed";defer func(){if err==nil{state="ok"};end,cancel:=context.WithTimeout(context.WithoutCancel(ctx),2*time.Second);defer cancel();_,_=db.Exec(end,"insert into chichi_tool_usage (tool_id,agent_id,state,duration_ms,created_at) values (?,?,?,?,?)",id,scope.AgentID,state,time.Since(started).Milliseconds(),time.Now().UTC())}()
 entry,e:=get(ctx,id);if e!=nil{return "",e};t:=entry.Tool;if !entry.Enabled||!t.Enabled||scope.Revision!=""&&scope.Revision!=entry.Revision{return "",errors.New("tool disabled or revision changed")};if e=t.Validate();e!=nil{return "",e};a,e:=t.Args(raw);if e!=nil{return "",e}
 if t.Kind=="catalog_query"{return catalogQuery(ctx,t,a)}
 if t.Kind=="get"{t,e=authorizedTool(ctx,entry);if e!=nil{return "",e};b,e:=request(ctx,t,"GET",a,nil);if e!=nil{return "",e};return project(b,t.Output)}
 if !allowApproval||scope.EventKey==""||scope.Scope==""{return "",errors.New("external mutations require a live conversation and human approval")}
 b,e:=json.Marshal(a);if e!=nil{return "",e};key:=Digest(scope.EventKey+"|"+id+"|"+string(b));sealed,e:=crypt.EncryptString(ctx,string(b));if e!=nil{return "",e};now:=time.Now().UTC()
 _,e=db.Table("chichi_tool_actions").Upsert(ctx,[]db.Values{{"id":key,"event_key":scope.EventKey,"scope":scope.Scope,"tool_id":id,"revision":entry.Revision,"agent_id":scope.AgentID,"state":"pending","ciphertext":sealed,"created_at":now,"updated_at":now}},[]string{"id"},[]string{"id"});if e!=nil{return "",e}
 return "Action submitted for human review. It has NOT executed. Reference: "+key[:12],nil
}
type Action struct{ID string `json:"id"`;EventKey string `json:"-"`;Scope string `json:"-"`;ToolID string `json:"tool_id"`;Revision string `json:"revision"`;AgentID string `json:"agent_id"`;OriginRevision *string `json:"-"`;State string `json:"state"`;Ciphertext string `json:"-"`;CreatedAt time.Time `json:"created_at"`;Arguments string `json:"arguments,omitempty"`}
func Actions(ctx context.Context)([]Action,error){rows,e:=db.Select[Action](ctx,"select id,event_key,scope,tool_id,revision,agent_id,origin_revision,state,ciphertext,created_at from chichi_tool_actions order by created_at desc limit 100");if e!=nil{return nil,e};for i:=range rows{if rows[i].State=="pending"{rows[i].Arguments,e=crypt.DecryptString(ctx,rows[i].Ciphertext);if e!=nil{return nil,e}}};return rows,nil}
func Review(ctx context.Context,id,decision string,authorized func(context.Context,Action)bool)error{
 if len(id)!=64||decision!="approve"&&decision!="reject"&&decision!="reconcile"{return errors.New("invalid review")}
 acquired,e:=cache.Lock("chichi:tool-action:"+id,65*time.Second).Run(ctx,func(ctx context.Context)error{
  rows,e:=db.Select[Action](ctx,"select id,event_key,scope,tool_id,revision,agent_id,origin_revision,state,ciphertext,created_at from chichi_tool_actions where id=?",id);if e!=nil{return e};if len(rows)!=1{return errors.New("action unavailable")};a:=rows[0];now:=time.Now().UTC()
  if decision=="reconcile"{if a.State!="unknown"{return errors.New("only unknown actions may be reconciled")};_,e=db.Exec(ctx,"update chichi_tool_actions set state='reviewed',updated_at=? where id=? and state='unknown'",now,id);return e}
  if a.State!="pending"{return errors.New("already reviewed")}
  if decision=="reject"{_,e=db.Exec(ctx,"update chichi_tool_actions set state='rejected',updated_at=? where id=? and state='pending'",now,id);return e}
  t,e:=get(ctx,a.ToolID);if e!=nil{return e};if !t.Enabled||t.Revision!=a.Revision||!authorized(ctx,a)||now.Sub(a.CreatedAt)>24*time.Hour{return errors.New("approval expired or authorization changed")}
  raw,e:=crypt.DecryptString(ctx,a.Ciphertext);if e!=nil{return e};args,e:=t.Tool.Args(json.RawMessage(raw));if e!=nil{return e}
  authorized,e:=authorizedTool(ctx,t);if e!=nil{return e};t.Tool=authorized
  res,e:=db.Exec(ctx,"update chichi_tool_actions set state='executing',updated_at=? where id=? and state='pending'",now,id);if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("approval conflict")}
  state:="executed"
  if t.Tool.Kind=="post_approval"{_,e=request(ctx,t.Tool,"POST",nil,args)}else if t.Tool.Kind=="mcp_approval"{e=callMCP(ctx,t.Tool,args)}else{e=errors.New("invalid action kind")}
  if e!=nil{state="unknown"}
  end,cancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second);defer cancel();_,e=db.Exec(end,"update chichi_tool_actions set state=?,updated_at=? where id=? and state='executing'",state,time.Now().UTC(),id);return e
 });if e!=nil{return e};if !acquired{return errors.New("action busy")};return nil
}
// Stateless JSON MCP servers only. Remote mutation is never replayed.
func callMCP(ctx context.Context,t Tool,args map[string]any)error{
 ctx,cancel:=context.WithTimeout(ctx,24*time.Second);defer cancel()
 s,e:=newMCP(ctx,t);if e!=nil{return e};defer func(){end,cancel:=context.WithTimeout(context.WithoutCancel(ctx),2*time.Second);defer cancel();s.close(end)}()
 raw,e:=s.send(ctx,"tools/call",map[string]any{"name":t.RemoteTool,"arguments":args},false);if e!=nil{return e};var result struct{JSONRPC string;ID int;Error json.RawMessage;Result *struct{IsError bool `json:"isError"`}};if json.Unmarshal(raw,&result)!=nil||result.JSONRPC!="2.0"||result.ID!=1||len(result.Error)>0&&string(result.Error)!="null"||result.Result==nil||result.Result.IsError{return errors.New("MCP result unconfirmed")};return nil
}
func Recover(ctx context.Context)error{_,e:=db.Exec(ctx,"update chichi_tool_actions set state='unknown',updated_at=? where state='executing' and updated_at<?",time.Now().UTC(),time.Now().UTC().Add(-2*time.Minute));return e}
func SortIDs(ids []string)[]string{out:=append([]string{},ids...);sort.Strings(out);return out}
