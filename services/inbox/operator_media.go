package inbox
import(
 "context";"errors";"regexp";"time"
 "app/services";"app/services/gateways";"app/services/operators"
 "go.laravel.com/cache";"go.laravel.com/db"
)
type MediaRecord struct{ID string `json:"id"`;Kind string `json:"kind"`;Status string `json:"status"`;CreatedAt time.Time `json:"created_at"`}
var uploadKey=regexp.MustCompile("^[a-f0-9-]{36}$")
func SendMedia(ctx context.Context,id int64,key string,a gateways.Attachment)error{
 if !uploadKey.MatchString(key){return errors.New("invalid upload key")}
 row,e:=db.SelectOne[Row](ctx,"select * from chichi_messages where id=?",id);if e!=nil{return e}
 acquired,e:=cache.Lock("chichi:conversation:"+row.Scope,200*time.Second).Run(ctx,func(ctx context.Context)error{
  r,e:=Load(ctx,row.EventKey);if e!=nil{return e};if !operators.CanScope(ctx,r.Scope){return errors.New("contact access denied")}
  s:=services.From(ctx);c,ok:=s.Gateways[r.GatewayID];if !s.LiveEnabled||s.GatewayConfigInvalid||!ok||!c.InboundSenderPolicyConfigured()||!c.CanSendMedia()||c.RouteHash()!=r.RouteHash||r.RemoteChange!=nil||(r.Status!="sent"&&r.Status!="human_pending"){return errors.New("media unavailable")}
  ctx=s.OutboundAuthorizedContext(ctx)
  m,e:=r.Message(ctx);if e!=nil||!c.AllowsMessage(m){return errors.New("route unavailable")}
  n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_controls where scope=? and paused=?",r.Scope,true);if e!=nil||n!=1{return errors.New("pause AI first")}
  n,e=db.SelectOne[int64](ctx,"select count(*) from chichi_operator_media where id=?",key);if e!=nil{return e};if n>0{return nil}
  n,e=db.SelectOne[int64](ctx,"select count(*) from chichi_operator_media where scope=? and status in ('sending','delivery_unknown')",r.Scope);if e!=nil||n>0{return errors.New("resolve earlier media delivery first")}
  now:=time.Now().UTC();_,e=db.Exec(ctx,"insert into chichi_operator_media (id,scope,message_id,kind,status,created_at,updated_at) values (?,?,?,?,?,?,?)",key,r.Scope,id,a.Kind,"sending",now,now);if e!=nil{return e}
  result:=c.SendMedia(ctx,m,a);var remote *string;if result.RemoteID!=""{remote=&result.RemoteID}
  _,e=db.Exec(ctx,"update chichi_operator_media set status=?,remote_id=?,updated_at=? where id=? and status='sending'",result.State,remote,time.Now().UTC(),key);return e
 });if e!=nil{return e};if !acquired{return errors.New("conversation busy")};return nil
}
func ReviewMedia(ctx context.Context,id int64,key,confirmation string)error{
 if confirmation!="REVIEWED"{return errors.New("verify remote delivery first")}
 row,e:=db.SelectOne[Row](ctx,"select * from chichi_messages where id=?",id);if e!=nil{return e}
 if !operators.CanScope(ctx,row.Scope){return errors.New("contact access denied")}
 _,e=db.Exec(ctx,"update chichi_operator_media set status='delivery_reviewed',updated_at=? where id=? and scope=? and status='delivery_unknown'",time.Now().UTC(),key,row.Scope);return e
}
func Action(ctx context.Context,id int64,action,value string)error{
 row,e:=db.SelectOne[Row](ctx,"select * from chichi_messages where id=?",id);if e!=nil{return e}
 acquired,e:=cache.Lock("chichi:conversation:"+row.Scope,200*time.Second).Run(ctx,func(ctx context.Context)error{
  r,e:=Load(ctx,row.EventKey);if e!=nil{return e};if !operators.CanScope(ctx,r.Scope){return errors.New("contact access denied")};s:=services.From(ctx);c,ok:=s.Gateways[r.GatewayID]
  if !s.LiveEnabled||!ok||!c.InboundSenderPolicyConfigured()||c.RouteHash()!=r.RouteHash||r.Status=="erased"||r.RemoteChange!=nil{return errors.New("action unavailable")}
  ctx=s.OutboundAuthorizedContext(ctx)
  m,e:=r.Message(ctx);if e!=nil{return e};if !c.OperatorAction(ctx,m,action,value){return errors.New("gateway did not confirm; inspect before retrying")};return nil
 });if e!=nil{return e};if !acquired{return errors.New("conversation busy")};return nil
}
