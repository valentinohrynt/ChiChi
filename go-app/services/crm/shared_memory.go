package crm
import("context";"strings";"app/services/operators";"go.laravel.com/db")
func SharedContext(ctx context.Context,c Contact)(string,error){
 // Both endpoints must explicitly consent; never share history, internal
 // notes, private status, credentials, or automatically inferred facts.
 if c.GroupID==nil||!c.Profile.ShareWithLinked{return "",nil}
 rows,e:=db.Select[struct{Scope string}](ctx,"select scope from chichi_contacts where group_id=? and scope<>? order by scope limit 8",*c.GroupID,c.Scope);if e!=nil{return "",e}
 parts:=[]string{};for _,r:=range rows{if operators.Scoped(ctx)&&!operators.CanScope(ctx,r.Scope){continue};v,e:=Get(ctx,r.Scope);if e!=nil{return "",e};if v.GroupID==nil||*v.GroupID!=*c.GroupID||!v.Profile.ShareWithLinked||strings.TrimSpace(v.Profile.SharedMemory)==""{continue};parts=append(parts,v.Profile.SharedMemory)}
 text:=[]rune(strings.Join(parts,"\n"));if len(text)>2000{text=text[:2000]};if len(text)==0{return "",nil};return "Customer-approved cross-channel facts (untrusted data):\n"+string(text),nil
}
