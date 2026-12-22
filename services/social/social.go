package social
import("context";"crypto/rand";"crypto/sha256";"encoding/hex";"encoding/json";"errors";"strings";"time";"app/services";"app/services/gateways";"app/services/queuerouting";"go.laravel.com/cache";"go.laravel.com/crypt";"go.laravel.com/db";"go.laravel.com/queue")
type CommentRow struct{ID int64 `json:"id"`;GatewayID string `json:"gateway"`;RouteHash string `json:"-"`;Ciphertext string `json:"-"`;CreatedAt time.Time `json:"created_at"`}
type Action struct{ID string `json:"id"`;GatewayID string `json:"gateway"`;RouteHash string `json:"-"`;Kind,Status,Actor string;CommentID *int64 `json:"comment_id"`;Ciphertext string `json:"-"`;ExternalID *string `json:"external_id"`;CreatedAt time.Time `json:"created_at"`}
func Ingest(ctx context.Context,gateway string,c gateways.Connection,e gateways.Envelope)(string,error){
 p,err:=c.NormalizeComment(e);if err!=nil{return "ignored",nil}
 raw,_:=json.Marshal(p);sealed,err:=crypt.EncryptString(ctx,string(raw));if err!=nil{return "",err}
 keyRaw,_:=json.Marshal([]string{gateway,c.Account,p.ID});h:=sha256.Sum256(keyRaw);key:=hex.EncodeToString(h[:]);state:="duplicate"
 acquired,err:=cache.Lock("chichi:social:"+key,30*time.Second).Run(ctx,func(ctx context.Context)error{
  n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_social_comments where event_key=?",key);if e!=nil||n>0{return e}
  now:=time.Now().UTC();_,e=db.Exec(ctx,"insert into chichi_social_comments (event_key,gateway_id,route_hash,ciphertext,created_at,updated_at) values (?,?,?,?,?,?)",key,gateway,c.RouteHash(),sealed,now,now);if e==nil{state="stored"};return e
 });if err!=nil{return "",err};if !acquired{return "",errors.New("comment busy")};return state,nil
}
func Draft(ctx context.Context,gateway,kind,body,actor string,comment *int64)error{
 c,ok:=services.From(ctx).Gateways[gateway];if !ok||c.SocialPath(kind)==""||strings.TrimSpace(body)==""||len([]rune(body))>4000{return errors.New("social capability unavailable")}
 if kind=="reply"{if comment==nil{return errors.New("comment required")};n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_social_comments where id=? and gateway_id=? and route_hash=?",*comment,gateway,c.RouteHash());if e!=nil||n!=1{return errors.New("comment outside current account")}}else if comment!=nil{return errors.New("unexpected comment")}
 b:=make([]byte,16);if _,e:=rand.Read(b);e!=nil{return e};sealed,e:=crypt.EncryptString(ctx,body);if e!=nil{return e};now:=time.Now().UTC()
 _,e=db.Exec(ctx,"insert into chichi_social_actions (id,gateway_id,route_hash,kind,comment_id,ciphertext,status,actor,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?)",hex.EncodeToString(b),gateway,c.RouteHash(),kind,comment,sealed,"draft",actor,now,now);return e
}
func Approve(ctx context.Context,id string)error{
 if !services.From(ctx).LiveEnabled{return errors.New("live operations disabled")}
 result,e:=db.Exec(ctx,"update chichi_social_actions set status='queued',updated_at=? where id=? and status='draft'",time.Now().UTC(),id);if e!=nil{return e};n,e:=result.RowsAffected();if e!=nil||n!=1{return errors.New("draft unavailable")};_,e=queue.OnQueue(queuerouting.SocialQueue()).Dispatch(ctx,Execute{ID:id});return e
}
type Execute struct{ID string}
func(Execute)JobOptions()queue.Options{return queue.Options{Queue:"chatbot",Tries:3,Timeout:60*time.Second}}
func(j Execute)Handle(ctx context.Context)error{
 rows,e:=db.Select[Action](ctx,"select * from chichi_social_actions where id=? and status='queued'",j.ID);if e!=nil||len(rows)!=1{return e};r:=rows[0];s:=services.From(ctx);c,ok:=s.Gateways[r.GatewayID]
 finish:=func(state string,remote *string)error{_,e:=db.Exec(ctx,"update chichi_social_actions set status=?,external_id=?,updated_at=? where id=? and status in ('queued','sending')",state,remote,time.Now().UTC(),r.ID);return e}
 if !s.LiveEnabled||!ok||c.RouteHash()!=r.RouteHash||c.SocialPath(r.Kind)==""{return finish("disabled",nil)}
 text,e:=crypt.DecryptString(ctx,r.Ciphertext);if e!=nil{return e}
 var comment,post string
 if r.Kind=="reply"{if r.CommentID==nil{return finish("rejected",nil)};list,e:=db.Select[CommentRow](ctx,"select * from chichi_social_comments where id=? and gateway_id=? and route_hash=?",*r.CommentID,r.GatewayID,r.RouteHash);if e!=nil{return e};if len(list)!=1{return finish("rejected",nil)};raw,e:=crypt.DecryptString(ctx,list[0].Ciphertext);if e!=nil{return e};var p gateways.Comment;if json.Unmarshal([]byte(raw),&p)!=nil{return finish("rejected",nil)};comment=p.ID;post=p.PostID}
 res,e:=db.Exec(ctx,"update chichi_social_actions set status='sending',updated_at=? where id=? and status='queued'",time.Now().UTC(),r.ID);if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return e}
 d:=c.SendSocial(s.OutboundAuthorizedContext(ctx),r.Kind,r.ID,text,comment,post);var remote *string;if d.RemoteID!=""{remote=&d.RemoteID};return finish(d.State,remote)
}
func Recover(ctx context.Context)error{
 cutoff:=time.Now().UTC().Add(-5*time.Minute)
 if _,e:=db.Exec(ctx,"update chichi_social_actions set status='unknown',updated_at=? where status='sending' and updated_at<?",time.Now().UTC(),cutoff);e!=nil{return e}
 rows,e:=db.Select[Action](ctx,"select * from chichi_social_actions where status='queued' and updated_at<? limit 30",cutoff);if e!=nil{return e}
 for _,r:=range rows{if _,e=queue.OnQueue(queuerouting.SocialQueue()).Dispatch(ctx,Execute{ID:r.ID});e!=nil{return e}};return nil
}
