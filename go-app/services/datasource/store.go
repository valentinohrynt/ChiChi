package datasource
import("context";"crypto/rand";"encoding/hex";"encoding/json";"errors";"time";"app/services/catalog";"go.laravel.com/cache";"go.laravel.com/crypt";"go.laravel.com/db";"go.laravel.com/queue")
type Row struct{ID string `json:"id"`;Ciphertext string `json:"-"`;Revision string `json:"revision"`;Status string `json:"status"`;Items int64 `json:"items"`;LastSync *time.Time `json:"last_sync"`;LastAttempt *time.Time `json:"last_attempt"`}
type Entry struct{Row;Config Config `json:"config"`;HasPassword bool `json:"has_password"`}
func list(ctx context.Context)([]Row,error){return db.Select[Row](ctx,"select id,ciphertext,revision,status,items,last_sync,last_attempt from chichi_data_sources order by id")}
func decode(ctx context.Context,r Row)(Config,error){var c Config;raw,e:=crypt.DecryptString(ctx,r.Ciphertext);if e!=nil{return c,e};e=json.Unmarshal([]byte(raw),&c);return c,e}
func Get(ctx context.Context,id string)(Row,Config,error){var c Config;if !sourceID.MatchString(id){return Row{},c,errors.New("invalid source")};r,e:=db.SelectOne[Row](ctx,"select id,ciphertext,revision,status,items,last_sync,last_attempt from chichi_data_sources where id=?",id);if e!=nil{return r,c,e};c,e=decode(ctx,r);return r,c,e}
func Entries(ctx context.Context)([]Entry,error){rows,e:=list(ctx);if e!=nil{return nil,e};out:=[]Entry{};for _,r:=range rows{c,e:=decode(ctx,r);if e!=nil{return nil,e};has:=c.Password!="";c.Password="";out=append(out,Entry{r,c,has})};return out,nil}
func Save(ctx context.Context,id,rev string,c Config)error{
 if !sourceID.MatchString(id){return errors.New("invalid source ID")}
 acquired,e:=cache.Lock("chichi:source:"+id,90*time.Second).Run(ctx,func(ctx context.Context)error{
  rows,e:=db.Select[Row](ctx,"select id,ciphertext,revision,status,items,last_sync,last_attempt from chichi_data_sources where id=?",id);if e!=nil{return e}
  if len(rows)>0{r:=rows[0];if r.Revision!=rev||r.Status=="queued"||r.Status=="running"{return errors.New("source revision changed or busy")}
   old,e:=decode(ctx,r);if e!=nil{return e}
   if c.Password==""&&c.Driver==old.Driver&&c.Host==old.Host&&c.Port==old.Port&&c.Database==old.Database&&c.Username==old.Username{c.Password=old.Password}
  }else if rev!=""{return errors.New("source revision changed")}
  if e=c.Validate();e!=nil{return e};if e=c.Test(ctx);e!=nil{return e}
  if c.Approved{views,e:=c.Discover(ctx);if e!=nil{return e};allowed:=map[string]bool{};for _,v:=range views{if v.Name==c.View{for _,col:=range v.Columns{allowed[col.Name]=true}}};m:=c.Mapping;for _,x:=range []string{m.SKU,m.Name,m.Category,m.Description,m.Price,m.Stock,m.Currency,m.Kind,m.Image}{if x!=""&&!allowed[x]{return errors.New("invalid mapping")}}}
  raw,e:=json.Marshal(c);if e!=nil{return e};sealed,e:=crypt.EncryptString(ctx,string(raw));if e!=nil{return e};b:=make([]byte,16);if _,e=rand.Read(b);e!=nil{return e};next:=hex.EncodeToString(b);now:=time.Now().UTC()
  return db.Transaction(ctx,func(ctx context.Context)error{
   if len(rows)==0{n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_data_sources");if e!=nil{return e};if n>=32{return errors.New("source limit reached")};_,e=db.Exec(ctx,"insert into chichi_data_sources (id,ciphertext,revision,status,items,created_at,updated_at) values (?,?,?,?,?,?,?)",id,sealed,next,"configured",0,now,now);return e}
   // Configuration changes revoke previously published data until a successful new snapshot.
   if _,e:=db.Exec(ctx,"update chichi_offerings set published=?,image_hash=null,updated_at=? where source_id=?",false,now,id);e!=nil{return e}
   res,e:=db.Exec(ctx,"update chichi_data_sources set ciphertext=?,revision=?,status=?,items=0,last_sync=null,last_attempt=null,updated_at=? where id=? and revision=?",sealed,next,"configured",now,id,rev);if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("source revision changed")};return nil
  })
 });if e!=nil{return e};if !acquired{return errors.New("source busy")};return nil
}
type SyncJob struct{ID,Revision string}
func(SyncJob)JobOptions()queue.Options{return queue.Options{Queue:"catalog",Tries:1,Timeout:60*time.Second}}
func Enqueue(ctx context.Context,id string)error{
 acquired,e:=cache.Lock("chichi:source:"+id,30*time.Second).Run(ctx,func(ctx context.Context)error{
  r,c,e:=Get(ctx,id);if e!=nil{return e};if !c.Enabled||!c.Approved||r.Status=="queued"||r.Status=="running"{return errors.New("source unavailable or busy")}
  now:=time.Now().UTC();res,e:=db.Exec(ctx,"update chichi_data_sources set status='queued',last_attempt=?,updated_at=? where id=? and revision=? and status not in ('queued','running')",now,now,id,r.Revision);if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("source busy")}
  if _,e=queue.OnQueue("catalog").Dispatch(ctx,SyncJob{ID:id,Revision:r.Revision});e!=nil{_,_=db.Exec(ctx,"update chichi_data_sources set status='failed',updated_at=? where id=? and revision=? and status='queued'",time.Now().UTC(),id,r.Revision)};return e
 });if e!=nil{return e};if !acquired{return errors.New("source busy")};return nil
}
func(j SyncJob)Handle(ctx context.Context)error{
 acquired,e:=cache.Lock("chichi:source:"+j.ID,90*time.Second).Run(ctx,func(ctx context.Context)error{
  r,c,e:=Get(ctx,j.ID);if e!=nil{return e};if r.Revision!=j.Revision||r.Status!="queued"{return nil}
  res,e:=db.Exec(ctx,"update chichi_data_sources set status='running',updated_at=? where id=? and revision=? and status='queued'",time.Now().UTC(),j.ID,j.Revision);if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return e}
  raw,e:=c.Snapshot(ctx);items:=0
  if e==nil{items,_,e=catalog.ImportSource(ctx,raw,j.ID)}
  end,cancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second);defer cancel()
  if e!=nil{_,e=db.Exec(end,"update chichi_data_sources set status='failed',updated_at=? where id=? and revision=? and status='running'",time.Now().UTC(),j.ID,j.Revision);return e}
  now:=time.Now().UTC();_,e=db.Exec(end,"update chichi_data_sources set status='synced',items=?,last_sync=?,updated_at=? where id=? and revision=? and status='running'",items,now,now,j.ID,j.Revision);return e
 });if e!=nil{return e};if !acquired{return errors.New("source busy")};return nil
}
func Schedule(ctx context.Context)error{
 // Interrupted work is never considered successful. A later scheduled full
 // snapshot may retry because import is transactional and source-owned.
 now:=time.Now().UTC();if _,e:=db.Exec(ctx,"update chichi_data_sources set status='interrupted',updated_at=? where status='running' and updated_at<?",now,now.Add(-5*time.Minute));e!=nil{return e}
 if _,e:=db.Exec(ctx,"update chichi_data_sources set status='interrupted',updated_at=? where status='queued' and updated_at<?",now,now.Add(-2*time.Hour));e!=nil{return e}
 rows,e:=list(ctx);if e!=nil{return e};for _,r:=range rows{c,e:=decode(ctx,r);if e!=nil||!c.Enabled||!c.Approved||c.Interval<5||r.Status=="queued"||r.Status=="running"{continue};if r.LastAttempt==nil||now.Sub(*r.LastAttempt)>=time.Duration(c.Interval)*time.Minute{_ = Enqueue(ctx,r.ID)}};return nil
}

func Disable(ctx context.Context,id,rev string)error{
 acquired,e:=cache.Lock("chichi:source:"+id,90*time.Second).Run(ctx,func(ctx context.Context)error{
  r,c,e:=Get(ctx,id);if e!=nil{return e};if r.Revision!=rev||r.Status=="running"||r.Status=="queued"{return errors.New("source busy or revision changed")}
  c.Enabled=false;c.Approved=false;c.Interval=0
  raw,e:=json.Marshal(c);if e!=nil{return e};sealed,e:=crypt.EncryptString(ctx,string(raw));if e!=nil{return e};b:=make([]byte,16);if _,e=rand.Read(b);e!=nil{return e};now:=time.Now().UTC()
  return db.Transaction(ctx,func(ctx context.Context)error{
   res,e:=db.Exec(ctx,"update chichi_data_sources set ciphertext=?,revision=?,status='disabled',updated_at=? where id=? and revision=?",sealed,hex.EncodeToString(b),now,id,rev);if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("source revision changed")}
   _,e=db.Exec(ctx,"update chichi_offerings set published=?,updated_at=? where source_id=?",false,now,id);return e
  })
 });if e!=nil{return e};if !acquired{return errors.New("source busy")};return nil
}
