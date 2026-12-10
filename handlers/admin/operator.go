package admin
import(
 "io";"strconv"
 "app/services/gateways";"app/services/inbox";"go.laravel.com/web"
)
func SendMedia(r *web.Request)*web.Response{
 id,e:=strconv.ParseInt(r.PathValue("id"),10,64);if e!=nil{return web.Abort(404)}
 file,_,e:=r.FormFile("file");if e!=nil{return web.Abort(422)};defer file.Close()
 b,e:=io.ReadAll(io.LimitReader(file,4*1024*1024+1));if e!=nil||len(b)>4*1024*1024{return web.Abort(413)}
 a,e:=gateways.ValidateAttachment(b,r.FormValue("kind"));if e!=nil||a.Kind=="document"{return web.Abort(422)}
 if inbox.SendMedia(r,id,r.FormValue("key"),a)!=nil{return web.Text("Media unavailable or uncertain. Check the conversation before repeating.").WithStatus(409)}
 return web.Redirect("/admin/messages/"+strconv.FormatInt(id,10))
}
func Action(r *web.Request)*web.Response{
 id,e:=strconv.ParseInt(r.PathValue("id"),10,64);if e!=nil{return web.Abort(404)}
 var f struct{Action string `json:"action"`;Value string `json:"value"`;Key string `json:"key"`};if r.BindInto(&f)!=nil{return web.Abort(422)}
 if f.Action=="review_media"{e=inbox.ReviewMedia(r,id,f.Key,f.Value)}else{e=inbox.Action(r,id,f.Action,f.Value)}
 if e!=nil{return web.Text("Action unavailable or unconfirmed.").WithStatus(409)}
 return web.Redirect("/admin/messages/"+strconv.FormatInt(id,10))
}
