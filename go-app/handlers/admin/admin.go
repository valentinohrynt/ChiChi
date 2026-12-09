package admin
import(
 "crypto/sha256"
 "crypto/subtle"
 "net/http"
 "strconv"
 "strings"
 "time"
 "app/services"
 "app/services/agent"
 "app/services/inbox"
 "go.laravel.com/crypt"
 "go.laravel.com/db"
 "go.laravel.com/inertia"
 "go.laravel.com/web"
)
func Auth(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
 s:=services.From(r.Context());w.Header().Set("Cache-Control","no-store, private");w.Header().Set("X-Frame-Options","DENY");w.Header().Set("X-Content-Type-Options","nosniff")
 if s.AdminUsername==""||len(s.AdminPassword)<16{http.NotFound(w,r);return}
 u,p,ok:=r.BasicAuth();a,b:=sha256.Sum256([]byte(u)),sha256.Sum256([]byte(s.AdminUsername));c,d:=sha256.Sum256([]byte(p)),sha256.Sum256([]byte(s.AdminPassword))
 if !ok||subtle.ConstantTimeCompare(a[:],b[:])&subtle.ConstantTimeCompare(c[:],d[:])!=1{w.Header().Set("WWW-Authenticate","Basic realm=ChiChi");http.Error(w,"Authentication required",401);return}
 next.ServeHTTP(w,r)
})}
type stateCount struct{Status string `json:"status"`;Total int64 `json:"total"`}
type gatewayView struct{ID string `json:"id"`;Kind string `json:"type"`;Enabled bool `json:"enabled"`;TextOnly bool `json:"text_only"`}
type turn struct{ID int64 `json:"id"`;Question string `json:"question"`;Answer string `json:"answer"`;Status string `json:"status"`;CreatedAt time.Time `json:"created_at"`}
func Dashboard(r *web.Request)*web.Response{
 s:=services.From(r);ai,rev,err:=services.AIConfig(r);if err!=nil{return web.Abort(503)}
 counts,err:=db.Select[stateCount](r,"select status,count(*) as total from chichi_messages where status!='erased' group by status");if err!=nil{return web.Abort(503)}
 gateways:=[]gatewayView{};for id,c:=range s.Gateways{gateways=append(gateways,gatewayView{id,c.Type,c.Enabled,true})}
 rows,err:=db.Select[inbox.Row](r,"select * from chichi_messages where status!='erased' order by id desc limit 30");if err!=nil{return web.Abort(503)}
 for i:=range rows{rows[i].Scope=rows[i].Scope[:8]}
 offerings,err:=db.Select[agent.Offering](r,"select sku,kind,name,category,description,price_minor,currency,stock from chichi_offerings where published=? order by name limit 100",true);if err!=nil{return web.Abort(503)}
 knowledge,err:=db.Select[agent.Knowledge](r,"select title,body from chichi_knowledge where published=? order by title limit 100",true);if err!=nil{return web.Abort(503)}
 return inertia.Render("Dashboard",inertia.Props{"live":s.LiveEnabled,"config_invalid":s.GatewayConfigInvalid,"counts":counts,"gateways":gateways,"rows":rows,"offerings":offerings,"knowledge":knowledge,"settings":map[string]any{"provider":ai.Provider,"model":ai.Model,"business":ai.Business,"has_key":ai.Key!="","revision":rev}}).WithHeader("Cache-Control","no-store, private")
}
func Detail(r *web.Request)*web.Response{
 id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil{return web.Abort(404)}
 m,err:=db.SelectOne[inbox.Row](r,"select * from chichi_messages where id=? and status!='erased'",id);if err!=nil{return web.Abort(404)}
 rows,err:=db.Select[inbox.Row](r,"select * from chichi_messages where scope=? and status!='erased' order by id desc limit 30",m.Scope);if err!=nil{return web.Abort(503)}
 turns:=[]turn{};for i:=len(rows)-1;i>=0;i--{x:=rows[i];msg,e:=x.Message(r);if e!=nil{return web.Abort(503)};a:="";if x.Answer!=nil{a,e=crypt.DecryptString(r,*x.Answer);if e!=nil{return web.Abort(503)}};turns=append(turns,turn{x.ID,msg.Text,a,x.Status,x.CreatedAt})}
 paused,err:=db.SelectOne[int64](r,"select count(*) from chichi_controls where scope=? and paused=?",m.Scope,true);if err!=nil{return web.Abort(503)}
 return inertia.Render("Conversation",inertia.Props{"id":id,"gateway":m.GatewayID,"status":m.Status,"paused":paused>0,"turns":turns})
}
func Control(r *web.Request)*web.Response{
 id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil{return web.Abort(404)}
 var f struct{Action string `json:"action"`;Text string `json:"text"`};if r.BindInto(&f)!=nil{return web.Abort(422)}
 if inbox.Control(r,id,f.Action,f.Text)!=nil{return web.Text("Control rejected or busy. Check the selected state and required confirmation.").WithStatus(409)}
 if f.Action=="erase"{return web.Redirect("/admin")};return web.Redirect("/admin/messages/"+strconv.FormatInt(id,10))
}
func Settings(r *web.Request)*web.Response{
 var f struct{Provider string `json:"provider"`;Model string `json:"model"`;Key string `json:"key"`;Business string `json:"business"`;Revision string `json:"revision"`}
 if r.BindInto(&f)!=nil||len(f.Key)>4096||len(f.Business)>255||strings.TrimSpace(f.Business)==""{return web.Abort(422)}
 if services.SaveAI(r,agent.Config{Provider:f.Provider,Model:f.Model,Key:f.Key,Business:f.Business},f.Revision)!=nil{return web.Text("Invalid AI settings or stale revision.").WithStatus(422)}
 return web.Redirect("/admin")
}
