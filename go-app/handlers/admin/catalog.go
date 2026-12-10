package admin
import("encoding/json";"app/services/catalog";"go.laravel.com/web")
func Catalog(r *web.Request)*web.Response{
 var f struct{Snapshot string `json:"snapshot"`};if r.BindInto(&f)!=nil||len(f.Snapshot)>16*1024*1024||!json.Valid([]byte(f.Snapshot)){return web.Abort(422)}
 if _,_,e:=catalog.Import(r,[]byte(f.Snapshot));e!=nil{return web.Text("Invalid snapshot. No records changed.").WithStatus(422)}
 section:=r.URL.Query().Get("section");if section=="knowledge"{return web.Redirect("/admin?section=knowledge")};return web.Redirect("/admin?section=catalog")
}
