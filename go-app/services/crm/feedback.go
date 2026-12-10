package crm
import("context";"errors";"time";"app/services/integrations";"go.laravel.com/cache";"go.laravel.com/db")
type feedbackMessage struct{ID int64;Scope,GatewayID,Status string;AgentID *string}
type Feedback struct{Scope string;Rating *int;ExpiresAt time.Time;SubmittedAt *time.Time}
func IssueFeedback(ctx context.Context,id int64)(string,error){
 if id<=0{return "",errors.New("invalid message")}
 rows,e:=db.Select[feedbackMessage](ctx,"select id,scope,gateway_id,status,agent_id from chichi_messages where id=? and status='sent' and remote_change is null and outgoing_change is null",id);if e!=nil{return "",e};if len(rows)!=1{return "",errors.New("feedback requires a delivered reply")};m:=rows[0];token,e:=integrations.NewID();if e!=nil{return "",e}
 acquired,e:=cache.Lock("chichi:conversation:"+m.Scope,30*time.Second).Run(ctx,func(ctx context.Context)error{
  n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_messages where id=? and scope=? and status='sent' and remote_change is null and outgoing_change is null",id,m.Scope);if e!=nil||n!=1{return errors.New("message unavailable")}
  existing,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_feedback where message_id=? and rating is not null",id);if e!=nil{return e};if existing>0{return errors.New("feedback already submitted")}
  now:=time.Now().UTC();return db.Transaction(ctx,func(ctx context.Context)error{if _,e=db.Exec(ctx,"delete from chichi_feedback where message_id=? and rating is null",id);e!=nil{return e};_,e=db.Exec(ctx,"insert into chichi_feedback (token_hash,scope,message_id,gateway_id,agent_id,expires_at,created_at) values (?,?,?,?,?,?,?)",integrations.Digest(token),m.Scope,id,m.GatewayID,m.AgentID,now.Add(7*24*time.Hour),now);return e})
 });if e!=nil{return "",e};if !acquired{return "",errors.New("conversation busy")};return token,nil
}
func FindFeedback(ctx context.Context,token string)(Feedback,error){var out Feedback;if len(token)!=32{return out,errors.New("invalid feedback link")};rows,e:=db.Select[Feedback](ctx,"select scope,rating,expires_at,submitted_at from chichi_feedback where token_hash=?",integrations.Digest(token));if e!=nil||len(rows)!=1{return out,errors.New("feedback unavailable")};out=rows[0];if out.Rating!=nil||!out.ExpiresAt.After(time.Now().UTC()){return out,errors.New("feedback link unavailable")};return out,nil}
func SubmitFeedback(ctx context.Context,token string,rating int)error{
 if rating<1||rating>5{return errors.New("invalid rating")};f,e:=FindFeedback(ctx,token);if e!=nil{return e}
 acquired,e:=cache.Lock("chichi:conversation:"+f.Scope,30*time.Second).Run(ctx,func(ctx context.Context)error{now:=time.Now().UTC();res,e:=db.Exec(ctx,"update chichi_feedback set rating=?,submitted_at=? where token_hash=? and rating is null and expires_at>?",rating,now,integrations.Digest(token),now);if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("feedback already submitted or expired")};return nil});if e!=nil{return e};if !acquired{return errors.New("feedback busy")};return nil
}
