package admin
import("io";"app/services";"app/services/indexworker";"app/services/operators";"app/services/vector";"go.laravel.com/web")
func Index(r *web.Request)*web.Response{
 var f struct{Limit int;Force bool};if r.BindInto(&f)!=nil{return web.Abort(422)}
 if indexworker.Start(r,f.Limit,f.Force)!=nil{return web.Redirect("/admin?section=indexing&operation=failed")};return web.Redirect("/admin?section=indexing&operation=queued")
}
func CatalogImage(r *web.Request)*web.Response{
 file,_,e:=r.FormFile("file");if e!=nil{return web.Abort(422)};defer file.Close()
 raw,e:=io.ReadAll(io.LimitReader(file,5*1024*1024+1));if e!=nil||len(raw)>5*1024*1024{return web.Abort(413)}
 if vector.AttachBytes(r,r.FormValue("sku"),raw)!=nil{return web.Redirect("/admin?section=catalog&operation=failed")};return web.Redirect("/admin?section=catalog&operation=saved")
}
func Operator(r *web.Request)*web.Response{
 var f struct{Username,Role,Password,Action string};if r.BindInto(&f)!=nil{return web.Abort(422)}
 if f.Username==services.From(r).AdminUsername||f.Action!="save"&&f.Action!="disable"{return web.Abort(422)}
 if operators.Set(r,f.Username,f.Role,f.Password,f.Action=="disable")!=nil{return web.Redirect("/admin?section=security&operation=failed")};return web.Redirect("/admin?section=security&operation=saved")
}
