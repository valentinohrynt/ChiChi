package inbox
import(
 "context"
 "app/services/crm"
 "app/services/operators"
 "app/services/queuerouting"
 "errors"
 "strings"
 "time"
 "unicode/utf8"
 "go.laravel.com/cache"
 "go.laravel.com/crypt"
 "go.laravel.com/db"
 "go.laravel.com/queue"
)
func Control(ctx context.Context,id int64,action,text string)error{return control(ctx,id,action,text,nil)}
func eraseBefore(ctx context.Context,id int64,cutoff time.Time)error{return control(ctx,id,"erase","ERASE",&cutoff)}
func control(ctx context.Context,id int64,action,text string,cutoff *time.Time)error{
 row,err:=db.SelectOne[Row](ctx,"select * from chichi_messages where id=?",id);if err!=nil{return err}
 dispatch:=false
 acquired,err:=cache.Lock("chichi:conversation:"+row.Scope,200*time.Second).Run(ctx,func(ctx context.Context)error{
  r,err:=Load(ctx,row.EventKey);if err!=nil{return err};if !operators.CanScope(ctx,r.Scope){return errors.New("contact access denied")};if r.Status=="erased"{return errors.New("erased conversation")}
  now:=time.Now().UTC()
  switch action{
  case "pause","resume":
   if action=="resume"{
    n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_messages where scope=? and status in ('human_pending','manual_ready','sending','delivery_unknown')",r.Scope);if e!=nil{return e};if n>0{return errors.New("resolve held or uncertain deliveries first")}
   }
   _,err:=db.Table("chichi_controls").Upsert(ctx,[]db.Values{{"scope":r.Scope,"paused":action=="pause","created_at":now,"updated_at":now}},[]string{"scope"},[]string{"paused","updated_at"});return err
  case "manual_reply":
   if r.RemoteChange!=nil||r.Status!="human_pending"||strings.TrimSpace(text)==""||utf8.RuneCountInString(text)>2000{return errors.New("invalid manual reply")}
   n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_controls where scope=? and paused=?",r.Scope,true);if e!=nil{return e};if n!=1{return errors.New("pause the conversation first")}
   sealed,e:=crypt.EncryptString(ctx,text);if e!=nil{return e}
   if r.PrivateSource!=nil{return errors.New("dismiss revoked private response; do not reuse its row for manual delivery")}
   return db.Transaction(ctx,func(ctx context.Context)error{changed,e:=Set(ctx,r.EventKey,"human_pending","manual_ready",&sealed,nil);if e!=nil||!changed{return e};if _,e=db.Exec(ctx,"update chichi_messages set agent_id=null,studio_revision=null where event_key=?",r.EventKey);e!=nil{return e};dispatch=true;return nil})
  case "dismiss":
   if r.Status!="human_pending"{return errors.New("only held messages may be dismissed")}
   _,err:=Set(ctx,r.EventKey,"human_pending","dismissed",nil,nil);return err
  case "review_unknown":
   if r.Status!="delivery_unknown"||text!="REVIEWED"{return errors.New("verify gateway manually and type REVIEWED")}
   _,err:=Set(ctx,r.EventKey,"delivery_unknown","delivery_reviewed",r.Answer,nil);return err
  case "erase":
   if cutoff!=nil{n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_messages where scope=? and status!='erased' and created_at>=?",r.Scope,*cutoff);if e!=nil||n>0{return errors.New("conversation active")}}
   if text!="ERASE"{return errors.New("type ERASE to confirm")}
   n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_messages where scope=? and status in ('pending','ready','manual_ready','sending','delivery_unknown','human_pending')",r.Scope);if e!=nil{return e};if n>0{return errors.New("unresolved conversation")}
   n,e=db.SelectOne[int64](ctx,"select count(*) from chichi_requests where scope=? and status in ('draft','processing','unknown','received')",r.Scope);if e!=nil{return e};if n>0{return errors.New("unresolved business requests")}
   n,e=db.SelectOne[int64](ctx,"select count(*) from chichi_operator_media where scope=? and status in ('sending','delivery_unknown')",r.Scope);if e!=nil||n>0{return errors.New("unresolved media delivery")}
   unresolved,e:=crm.HasUnresolvedAction(ctx,r.Scope);if e!=nil{return e};if unresolved{return errors.New("unresolved external tool action")}
   sealed,e:=crypt.EncryptString(ctx,"{}");if e!=nil{return e}
   return db.Transaction(ctx,func(ctx context.Context)error{
    _,e:=db.Exec(ctx,"update chichi_messages set payload=?,transcript=null,answer=null,agent_trace=null,studio_revision=null,agent_id=null,outgoing_id=null,chat_key=null,remote_change=null,outgoing_change=null,receipt=null,status='erased',updated_at=? where scope=?",sealed,now,r.Scope);if e!=nil{return e}
    _,e=db.Exec(ctx,"delete from chichi_operator_media where scope=?",r.Scope);if e!=nil{return e}
    if e=crm.Erase(ctx,r.Scope);e!=nil{return e};_,e=db.Exec(ctx,"delete from chichi_controls where scope=?",r.Scope);return e
   })
  default:return errors.New("unknown control")
  }
 })
 if err!=nil{return err};if !acquired{return errors.New("conversation busy")}
 if dispatch{_,err=queue.OnQueue(queuerouting.Conversation(row.Scope)).Dispatch(ctx,Process{EventKey:row.EventKey})}
 return err
}
