package admin
import(
 "encoding/json"
 "strings"
 "app/services"
 "app/services/agent"
 "app/services/operators"
 "go.laravel.com/inertia"
 "go.laravel.com/web"
)
func AgentStudio(r *web.Request)*web.Response{
 if operators.Role(r)!="admin"{return web.Abort(403)}
 s,revision,e:=agent.LoadStudio(r);if e!=nil{return web.Abort(503)}
 docs,e:=agent.ListDocuments(r);if e!=nil{return web.Abort(503)}
 gatewayIDs:=[]string{};for id:=range services.From(r).Gateways{gatewayIDs=append(gatewayIDs,id)}
 return inertia.Render("Agents",inertia.Props{"role":"admin","studio":s,"revision":revision,"documents":docs,"gateways":gatewayIDs,"result":r.URL.Query().Get("result")})
}
func SaveAgentStudio(r *web.Request)*web.Response{
 if operators.Role(r)!="admin"{return web.Abort(403)}
 var f struct{Snapshot string `json:"snapshot"`;Revision string `json:"revision"`}
 if r.BindInto(&f)!=nil||len(f.Snapshot)>28000{return web.Abort(422)}
 var s agent.StudioConfig
 d:=json.NewDecoder(strings.NewReader(f.Snapshot));d.DisallowUnknownFields();if d.Decode(&s)!=nil||!json.Valid([]byte(f.Snapshot)){return web.Abort(422)}
 base,_,e:=services.AIConfig(r);if e!=nil{return web.Abort(503)}
 for _,p:=range s.Agents{if p.Model!=""{candidate:=base;candidate.Model=p.Model;if candidate.Validate()!=nil{return web.Text("Invalid model override for global provider.").WithStatus(422)}}}
 for id:=range s.Gateways{if _,ok:=services.From(r).Gateways[id];!ok{return web.Text("Unknown gateway assignment.").WithStatus(422)}}
 if e=agent.SaveStudio(r,s,f.Revision);e!=nil{return web.Text(e.Error()).WithStatus(422)}
 return web.Redirect("/admin/agents?result=saved")
}
func AgentDocument(r *web.Request)*web.Response{
 if operators.Role(r)!="admin"{return web.Abort(403)}
 var f struct{Action string `json:"action"`;ID string `json:"id"`;Title string `json:"title"`;Text string `json:"text"`;Filename string `json:"filename"`;Data string `json:"data"`}
 if r.BindInto(&f)!=nil{return web.Abort(422)}
 if f.Action=="delete"{if e:=agent.DeleteDocument(r,f.ID);e!=nil{return web.Text(e.Error()).WithStatus(422)};return web.Redirect("/admin/agents?result=deleted")}
 if f.Action!="upload"{return web.Abort(422)}
 body:=f.Text
 if f.Data!=""{var e error;body,e=agent.ExtractDocument(r,f.Filename,f.Data);if e!=nil{return web.Text(e.Error()).WithStatus(422)}}
 if _,e:=agent.SaveDocument(r,f.Title,body);e!=nil{return web.Text(e.Error()).WithStatus(422)}
 return web.Redirect("/admin/agents?result=uploaded")
}
