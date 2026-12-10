package admin
import("app/services/integrations";"app/services/operators";"go.laravel.com/inertia";"go.laravel.com/web")
func Plugins(r *web.Request)*web.Response{
 if operators.Role(r)!="admin"{return web.Abort(403)};items,e:=integrations.PluginCatalog();if e!=nil{return web.Text("Invalid host plugin catalog.").WithStatus(422)}
 return inertia.Render("Plugins",inertia.Props{"role":"admin","plugins":items,"result":r.URL.Query().Get("result")})
}
func PluginPreview(r *web.Request)*web.Response{
 if operators.Role(r)!="admin"{return web.Abort(403)};var f struct{Manifest string};if r.BindInto(&f)!=nil{return web.Abort(422)};m,e:=integrations.ParsePlugin(f.Manifest);if e!=nil{return web.JSON(map[string]string{"error":e.Error()}).WithStatus(422)};return web.JSON(m)
}
func PluginImport(r *web.Request)*web.Response{
 if operators.Role(r)!="admin"{return web.Abort(403)};var f struct{Manifest,PluginID,ToolID,NewID,Confirmation string};if r.BindInto(&f)!=nil||f.Confirmation!="IMPORT"{return web.Abort(422)}
 var m integrations.PluginManifest;var e error;if f.Manifest!=""{m,e=integrations.ParsePlugin(f.Manifest)}else{items,err:=integrations.PluginCatalog();if err!=nil{return web.Abort(422)};for _,x:=range items{if x.ID==f.PluginID{m=x;break}}}
 if e==nil{e=integrations.ImportPluginTool(r,m,f.ToolID,f.NewID)};if e!=nil{return web.Text(e.Error()).WithStatus(422)};return web.Redirect("/admin/plugins?result=disabled_draft_imported")
}
