package integrations
import("context";"encoding/json";"errors";"strings";"sort")
type Discovered struct{Name string `json:"name"`;Description string `json:"description"`;Parameters []Parameter `json:"parameters"`;Compatible bool `json:"compatible"`;InputSchema json.RawMessage `json:"input_schema,omitempty"`}
type discoveryResponse struct{JSONRPC string;ID int;Error json.RawMessage;Result *struct{Tools []struct{Name,Description string;InputSchema json.RawMessage `json:"inputSchema"`};NextCursor string `json:"nextCursor"`}}
func parseDiscovery(raw []byte)([]Discovered,string,error){
 var r discoveryResponse;if json.Unmarshal(raw,&r)!=nil||r.JSONRPC!="2.0"||r.ID!=1||r.Result==nil||len(r.Error)>0&&string(r.Error)!="null"{return nil,"",errors.New("invalid MCP discovery response")}
 out:=[]Discovered{};for _,t:=range r.Result.Tools{if len(out)>=100{break};if !fieldPattern.MatchString(t.Name){continue};d:=Discovered{Name:t.Name,Description:t.Description,Parameters:[]Parameter{}};if len(d.Description)>700{d.Description=string([]rune(d.Description)[:min(len([]rune(d.Description)),175)])};if strings.TrimSpace(d.Description)==""{d.Description="Call "+d.Name}
 var schema struct{Type string;Properties map[string]json.RawMessage;Required []string;AdditionalProperties json.RawMessage}
 if json.Unmarshal(t.InputSchema,&schema)==nil&&schema.Type=="object"&&len(schema.Properties)<=10&&len(schema.Required)==len(schema.Properties)&&string(schema.AdditionalProperties)=="false"{
  d.Compatible=true;seen:=map[string]bool{};for _,name:=range schema.Required{p,ok:=schema.Properties[name];var v struct{Type,Description string};if !ok||seen[name]||!fieldPattern.MatchString(name)||json.Unmarshal(p,&v)!=nil||v.Type!="string"&&v.Type!="integer"&&v.Type!="boolean"{d.Compatible=false;break};seen[name]=true
   // Reject constraints the local manifest cannot preserve.
   var fields map[string]json.RawMessage;_ =json.Unmarshal(p,&fields);for k:=range fields{if k!="type"&&k!="description"&&k!="title"{d.Compatible=false}};if len(v.Description)>300{v.Description=""};d.Parameters=append(d.Parameters,Parameter{Name:name,Type:v.Type,Description:v.Description})
  };var root map[string]json.RawMessage;_ =json.Unmarshal(t.InputSchema,&root);for k:=range root{if k!="type"&&k!="properties"&&k!="required"&&k!="additionalProperties"&&k!="title"&&k!="description"&&k!="$schema"{d.Compatible=false}};sort.Slice(d.Parameters,func(i,j int)bool{return d.Parameters[i].Name<d.Parameters[j].Name})
 };if !d.Compatible&&hasNestedProperty(t.InputSchema){if _,e:=schemaMap(t.InputSchema);e==nil{d.Compatible=true;d.Parameters=[]Parameter{};d.InputSchema=t.InputSchema}};out=append(out,d)}
 if len(r.Result.NextCursor)>1000{return nil,"",errors.New("invalid MCP cursor")};return out,r.Result.NextCursor,nil
}
func hasNestedProperty(raw json.RawMessage)bool{var root struct{Type string;Properties map[string]json.RawMessage};if json.Unmarshal(raw,&root)!=nil||root.Type!="object"{return false};for _,p:=range root.Properties{var v struct{Type string};if json.Unmarshal(p,&v)==nil&&(v.Type=="object"||v.Type=="array"){return true}};return false}
func Discover(ctx context.Context,endpoint,token,id,protocol string)([]Discovered,error){
 if id!=""&&token==""{old,e:=get(ctx,id);if e!=nil{return nil,e};if old.Tool.Endpoint!=endpoint||old.Tool.Kind!="mcp_approval"{return nil,errors.New("stored credential does not match endpoint")};v,e:=authorizedTool(ctx,old);if e!=nil{return nil,e};token=v.Token}
 t:=Tool{ID:"discovery",Kind:"mcp_approval",Endpoint:endpoint,Token:token,Description:"Discovery",RemoteTool:"discovery",Protocol:protocol};if e:=t.Validate();e!=nil{return nil,e}
 session,e:=newMCP(ctx,t);if e!=nil{return nil,e};defer session.close(ctx)
 out:=[]Discovered{};cursor:="";seen:=map[string]bool{}
 for i:=0;i<3;i++{p:=map[string]any{};if cursor!=""{p["cursor"]=cursor}
  raw,e:=session.send(ctx,"tools/list",p,false);if e!=nil{return nil,e};list,next,e:=parseDiscovery(raw);if e!=nil{return nil,e};for _,d:=range list{if !seen[d.Name]{seen[d.Name]=true;out=append(out,d)}};if next==""{return out,nil};if next==cursor||len(out)>=100{break};cursor=next
 };return out,nil
}
