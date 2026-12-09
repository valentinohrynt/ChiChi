package indexworker
import("context";"crypto/rand";"encoding/hex";"errors";"time";"app/services";"go.laravel.com/cache";"go.laravel.com/db";"go.laravel.com/queue")
type Run struct{ID string;Limit int;Force bool}
func(Run)JobOptions()queue.Options{return queue.Options{Queue:"catalog",Tries:1,Timeout:time.Hour}}
func Start(ctx context.Context,limit int,force bool)error{
 if limit<1||limit>100||!services.From(ctx).Vector.Enabled{return errors.New("indexing unavailable")}
 acquired,e:=cache.Lock("chichi:index-dispatch",30*time.Second).Run(ctx,func(ctx context.Context)error{
  n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_index_runs where status in ('queued','running')");if e!=nil||n>0{return errors.New("indexing already queued")}
  b:=make([]byte,16);if _,e=rand.Read(b);e!=nil{return e};id:=hex.EncodeToString(b);now:=time.Now().UTC()
  _,e=db.Exec(ctx,"insert into chichi_index_runs (id,status,items,created_at,updated_at) values (?,?,?,?,?)",id,"queued",0,now,now);if e!=nil{return e}
  if _,e=queue.OnQueue("catalog").Dispatch(ctx,Run{ID:id,Limit:limit,Force:force});e!=nil{_,_=db.Exec(ctx,"update chichi_index_runs set status='failed',updated_at=? where id=? and status='queued'",time.Now().UTC(),id)};return e
 });if e!=nil{return e};if !acquired{return errors.New("index dispatch busy")};return nil
}
func(j Run)Handle(ctx context.Context)error{
 result,e:=db.Exec(ctx,"update chichi_index_runs set status='running',updated_at=? where id=? and status='queued'",time.Now().UTC(),j.ID);if e!=nil{return e};n,e:=result.RowsAffected();if e!=nil||n!=1{return e}
 items,e:=services.From(ctx).Vector.Index(ctx,j.Limit,j.Force);state:="success";if e!=nil{state="failed"}
 end,cancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second);defer cancel()
 _,err:=db.Exec(end,"update chichi_index_runs set status=?,items=?,updated_at=? where id=? and status='running'",state,items,time.Now().UTC(),j.ID);return err
}
func Recover(ctx context.Context)error{_,e:=db.Exec(ctx,"update chichi_index_runs set status='interrupted',updated_at=? where status in ('queued','running') and updated_at<?",time.Now().UTC(),time.Now().UTC().Add(-2*time.Hour));return e}
