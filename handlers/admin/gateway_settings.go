package admin
import("strings";"app/services";"app/services/gateways";"go.laravel.com/web")
func GatewaySettings(r *web.Request)*web.Response{
 var f struct{ID string `json:"id"`;Revision string `json:"revision"`;Connection gateways.Connection `json:"connection"`}
 if r.BindInto(&f)!=nil{return web.Abort(422)}
 clean:=func(items []string)[]string{out:=[]string{};for _,v:=range items{if v=strings.TrimSpace(v);v!=""{out=append(out,v)}};return out};f.Connection.Allowed=clean(f.Connection.Allowed);f.Connection.Blocked=clean(f.Connection.Blocked)
 if services.SaveGateway(r,f.ID,f.Connection,f.Revision)!=nil{return web.Redirect("/admin?section=gateways&gateway_save=failed")}
 return web.Redirect("/admin?section=gateways&gateway_save=ok")
}
