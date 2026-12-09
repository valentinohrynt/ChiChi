package inbox

import (
 "context"
 "errors"
 "time"

 "app/services"
 "app/services/agent"
 "app/services/gateways"
 "go.laravel.com/cache"
 "go.laravel.com/crypt"
 "go.laravel.com/db"
 "go.laravel.com/queue"
)
type Process struct{EventKey string}
func(Process) JobOptions()queue.Options{return queue.Options{Queue:"chatbot",Tries:4,Backoff:[]time.Duration{10*time.Second,30*time.Second,60*time.Second},Timeout:150*time.Second}}
func(j Process) Handle(ctx context.Context)error{
 s:=services.From(ctx)
 if !s.LiveEnabled||s.GatewayConfigInvalid{return nil}
 r,err:=Load(ctx,j.EventKey);if err!=nil{return err}
 acquired,err:=cache.Lock("chichi:conversation:"+r.Scope,200*time.Second).Run(ctx,func(ctx context.Context)error{
  r,err:=Load(ctx,j.EventKey);if err!=nil{return err}
  if r.RemoteChange!=nil{return nil}
  if r.Status!="pending"&&r.Status!="ready"&&r.Status!="manual_ready"{return nil}
  m,err:=r.Message(ctx);if err!=nil{return err}
  c,ok:=s.Gateways[r.GatewayID]
  if !ok||c.AllowAll||len(c.Allowed)==0||c.RouteHash()!=r.RouteHash||!c.AllowsMessage(m){_,err=Set(ctx,r.EventKey,r.Status,"gateway_unavailable",nil,nil);return err}
  // Older unresolved rows must finish before a new turn is processed.
  earlier,err:=db.SelectOne[int64](ctx,"select count(*) from chichi_messages where scope=? and id<? and status in ('pending','ready','sending','delivery_unknown','human_pending','manual_ready')",r.Scope,r.ID)
  if err!=nil{return err};if earlier>0{return errors.New("earlier conversation turn unresolved")}
  paused,err:=db.SelectOne[int64](ctx,"select count(*) from chichi_controls where scope=? and paused=?",r.Scope,true)
  if err!=nil{return err};if paused>0&&r.Status!="manual_ready"{_,err=Set(ctx,r.EventKey,r.Status,"human_pending",nil,nil);return err}
  if m.MediaKind=="video"&&r.Status!="manual_ready"{_,err=Set(ctx,r.EventKey,r.Status,"human_pending",nil,nil);return err}
  if r.Status=="manual_ready"&&paused==0{return errors.New("manual reply requires paused conversation")}
  if r.Status=="pending"{
   if r.GenerationAttempts>=3{_,err=Set(ctx,r.EventKey,"pending","failed",nil,nil);return err}
   _,err=db.Exec(ctx,"update chichi_messages set generation_attempts=generation_attempts+1,updated_at=? where event_key=? and status=?",time.Now().UTC(),r.EventKey,"pending");if err!=nil{return err}
   hist,err:=History(ctx,r);if err!=nil{return err}
   ai,_,err:=services.AIConfig(ctx);if err!=nil{return err}
   question:=m.Text;var attachments []gateways.Attachment
   answer:=""
   if m.MediaKind!=""{
    a,e:=c.Download(ctx,m)
    if e!=nil{answer="Maaf, lampiran tidak dapat dibaca. Silakan kirim keterangan teks."}else if a.Kind=="audio"{
     transcript,e:=agent.Transcribe(ctx,s.TranscriptionKey,s.TranscriptionModel,a);if e!=nil{answer="Maaf, audio tidak dapat dibaca. Silakan kirim pesan teks."}else{question+="\n[Voice transcript: "+transcript+"]"}
    }else{attachments=append(attachments,a)}
   }
   if answer==""{answer,err=agent.Run(ctx,ai,question,hist,m.QuoteID,attachments...);if err!=nil{return err}}
   sealed,err:=crypt.EncryptString(ctx,answer);if err!=nil{return err}
   changed,err:=Set(ctx,r.EventKey,"pending","ready",&sealed,nil);if err!=nil||!changed{return err}
   r.Answer=&sealed;r.Status="ready"
  }
  if r.Answer==nil{return errors.New("missing prepared reply")}
  answer,err:=crypt.DecryptString(ctx,*r.Answer);if err!=nil{return err}
  changed,err:=Set(ctx,r.EventKey,r.Status,"sending",r.Answer,nil);if err!=nil||!changed{return err}
  result:=c.SendText(ctx,m,answer)
  var remote *string;if result.RemoteID!=""{remote=&result.RemoteID}
  // If persistence fails after send, recovery marks sending as unknown, never retries it.
  _,err=Set(ctx,r.EventKey,"sending",result.State,r.Answer,remote);return err
 })
 if err!=nil{return err};if !acquired{return errors.New("conversation busy")};return nil
}
func History(ctx context.Context,r Row)([]agent.Turn,error){
 rows,err:=db.Select[Row](ctx,"select * from chichi_messages where scope=? and id<? and status='sent' and remote_change is null and outgoing_change is null and created_at>=? order by id desc limit 10",r.Scope,r.ID,r.CreatedAt.Add(-30*time.Minute))
 if err!=nil{return nil,err}
 result:=make([]agent.Turn,0,len(rows))
 for i:=len(rows)-1;i>=0;i--{x:=rows[i];if x.Answer==nil{continue};m,e:=x.Message(ctx);if e!=nil{return nil,e};a,e:=crypt.DecryptString(ctx,*x.Answer);if e!=nil{return nil,e};result=append(result,agent.Turn{Customer:m.Text,Assistant:a})}
 return result,nil
}
