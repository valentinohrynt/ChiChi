package campaigns
import("app/services/runtimeoptions";"context";"errors";"strings";"time";"unicode/utf8";"app/services";"app/services/crm";"app/services/inbox";"app/services/integrations";"go.laravel.com/cache";"go.laravel.com/crypt";"go.laravel.com/db")
type Campaign struct{ID string `json:"id"`;Name string `json:"name"`;State string `json:"state"`;Ciphertext string `json:"-"`;DueAt time.Time `json:"due_at"`;Text string `json:"text,omitempty"`}
type Target struct{ID string `json:"id"`;CampaignID string `json:"campaign_id"`;Scope string `json:"scope"`;MessageID int64 `json:"message_id"`;RouteHash string `json:"-"`;State string `json:"state"`;UpdatedAt time.Time `json:"updated_at"`}
func Enabled()bool{return runtimeoptions.Get("CHICHI_CAMPAIGNS_ENABLED")=="true"}
func List(ctx context.Context)([]Campaign,[]Target,error){
 rows,e:=db.Select[Campaign](ctx,"select id,name,state,ciphertext,due_at from chichi_campaigns order by created_at desc limit 30");if e!=nil{return nil,nil,e};for i:=range rows{rows[i].Text,e=crypt.DecryptString(ctx,rows[i].Ciphertext);if e!=nil{return nil,nil,e}}
 ids:=[]string{};for _,r:=range rows{ids=append(ids,r.ID)};targets:=[]Target{};if len(ids)>0{targets,e=db.Select[Target](ctx,"select id,campaign_id,scope,message_id,route_hash,state,updated_at from chichi_campaign_targets where campaign_id in (?) order by updated_at desc limit 600",db.In(ids))};return rows,targets,e
}
func Create(ctx context.Context,name,text string,due time.Time,scopes []string)(string,error){
 if strings.TrimSpace(name)==""||len(name)>100||strings.TrimSpace(text)==""||utf8.RuneCountInString(text)>1000||!utf8.ValidString(text)||len(scopes)==0||len(scopes)>20||due.Before(time.Now().Add(-time.Minute))||due.After(time.Now().Add(30*24*time.Hour)){return "",errors.New("invalid campaign draft")}
 id,e:=integrations.NewID();if e!=nil{return "",e};sealed,e:=crypt.EncryptString(ctx,text+"\n\nReply STOP to opt out of future campaign messages.");if e!=nil{return "",e}
 seen:=map[string]bool{};now:=time.Now().UTC();targets:=[]Target{}
 for _,scope:=range scopes{if !crm.ValidScope(scope)||seen[scope]||!crm.HasCampaignConsent(ctx,scope){return "",errors.New("recipient is not explicitly consented")};seen[scope]=true
  rows,e:=db.Select[inbox.Row](ctx,"select * from chichi_messages where scope=? and status='sent' and remote_change is null and outgoing_change is null order by id desc limit 1",scope);if e!=nil{return "",e};if len(rows)!=1{return "",errors.New("recipient has no verified direct conversation")}
  r:=rows[0];targets=append(targets,Target{ID:integrations.Digest(id+"|"+scope),CampaignID:id,Scope:scope,MessageID:r.ID,RouteHash:r.RouteHash,State:"pending"})
 }
 e=db.Transaction(ctx,func(ctx context.Context)error{if _,e:=db.Exec(ctx,"insert into chichi_campaigns (id,name,state,ciphertext,due_at,created_at,updated_at) values (?,?,?,?,?,?,?)",id,name,"draft",sealed,due.UTC(),now,now);e!=nil{return e};for _,v:=range targets{if _,e:=db.Exec(ctx,"insert into chichi_campaign_targets (id,campaign_id,scope,message_id,route_hash,state,created_at,updated_at) values (?,?,?,?,?,?,?,?)",v.ID,id,v.Scope,v.MessageID,v.RouteHash,v.State,now,now);e!=nil{return e}};return nil});return id,e
}
func Review(ctx context.Context,id,action,confirmation string)error{
 if len(id)!=32||action!="approve"&&action!="cancel"&&action!="reconcile"{return errors.New("invalid campaign action")}
 ok,e:=cache.Lock("chichi:campaign-scheduler",40*time.Second).Run(ctx,func(ctx context.Context)error{
  if action=="reconcile"{return errors.New("reconcile individual target instead")}
  now:=time.Now().UTC();if action=="approve"{if confirmation!="APPROVE"||!Enabled()||!services.From(ctx).LiveEnabled{return errors.New("campaign live mode not enabled")};res,e:=db.Exec(ctx,"update chichi_campaigns set state='approved',updated_at=? where id=? and state='draft' and due_at>=?",now,id,now.Add(-time.Minute));if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("draft unavailable")};return nil}
  return db.Transaction(ctx,func(ctx context.Context)error{res,e:=db.Exec(ctx,"update chichi_campaigns set state='cancelled',updated_at=? where id=? and state in ('draft','approved')",now,id);if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("campaign unavailable")};_,e=db.Exec(ctx,"update chichi_campaign_targets set state='cancelled',updated_at=? where campaign_id=? and state='pending'",now,id);return e})
 });if e!=nil{return e};if !ok{return errors.New("campaign scheduler busy")};return nil
}
func Reconcile(ctx context.Context,id,confirmation string)error{if len(id)!=64||confirmation!="REVIEWED"{return errors.New("verify gateway delivery before reconciliation")};_,e:=db.Exec(ctx,"update chichi_campaign_targets set state='reviewed',updated_at=? where id=? and state='delivery_unknown'",time.Now().UTC(),id);return e}
func Schedule(ctx context.Context)error{
 if !Enabled(){return nil}
 ok,e:=cache.Lock("chichi:campaign-scheduler",45*time.Second).Run(ctx,func(ctx context.Context)error{
  now:=time.Now().UTC();if _,e:=db.Exec(ctx,"update chichi_campaign_targets set state='delivery_unknown',updated_at=? where state='sending' and updated_at<?",now,now.Add(-2*time.Minute));e!=nil{return e}
  if _,e:=db.Exec(ctx,"update chichi_campaigns set state='completed',updated_at=? where state='approved' and not exists (select 1 from chichi_campaign_targets t where t.campaign_id=chichi_campaigns.id and t.state in ('pending','sending'))",now);e!=nil{return e}
  cfg:=services.From(ctx);if !cfg.LiveEnabled||cfg.GatewayConfigInvalid{return nil}
  rows,e:=db.Select[Target](ctx,"select t.id,t.campaign_id,t.scope,t.message_id,t.route_hash,t.state,t.updated_at from chichi_campaign_targets t join chichi_campaigns c on t.campaign_id=c.id where c.state='approved' and c.due_at<=? and t.state='pending' order by c.due_at,t.id limit 1",now);if e!=nil||len(rows)==0{return e};target:=rows[0]
  _,e=cache.Lock("chichi:conversation:"+target.Scope,30*time.Second).Run(ctx,func(ctx context.Context)error{
   finish:=func(state string)error{_,e:=db.Exec(ctx,"update chichi_campaign_targets set state=?,updated_at=? where id=? and state='pending'",state,time.Now().UTC(),target.ID);return e}
   if !crm.HasCampaignConsent(ctx,target.Scope){return finish("opted_out")}
   c,e:=db.SelectOne[Campaign](ctx,"select id,state,ciphertext,due_at from chichi_campaigns where id=?",target.CampaignID);if e!=nil{return e};if c.State!="approved"{return finish("cancelled")};if now.Sub(c.DueAt)>24*time.Hour{return finish("expired")}
   r,e:=db.SelectOne[inbox.Row](ctx,"select * from chichi_messages where id=? and scope=?",target.MessageID,target.Scope);if e!=nil{return finish("unavailable")}
   g,exists:=cfg.Gateways[r.GatewayID];if !exists||!g.Enabled||!g.InboundSenderPolicyConfigured()||g.RouteHash()!=target.RouteHash||r.RouteHash!=target.RouteHash||r.Status!="sent"||r.RemoteChange!=nil||r.OutgoingChange!=nil||now.Sub(r.CreatedAt)>24*time.Hour{return finish("unavailable")}
   m,e:=r.Message(ctx);if e!=nil||!g.AllowsMessage(m){return finish("unavailable")}
   n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_controls where scope=? and paused=?",target.Scope,true);if e!=nil{return e};if n>0{return finish("human_paused")}
   n,e=db.SelectOne[int64](ctx,"select count(*) from chichi_messages where scope=? and status in ('pending','ready','manual_ready','sending','human_pending','delivery_unknown')",target.Scope);if e!=nil{return e};if n>0{return finish("conversation_busy")}
   // No repeated outreach within 24 hours, including uncertain attempts.
   n,e=db.SelectOne[int64](ctx,"select count(*) from chichi_campaign_targets where scope=? and id<>? and state in ('sent','sending','delivery_unknown','reviewed') and updated_at>=?",target.Scope,target.ID,now.Add(-24*time.Hour));if e!=nil{return e};if n>0{return finish("recent_campaign")}
   text,e:=crypt.DecryptString(ctx,c.Ciphertext);if e!=nil{return e};res,e:=db.Exec(ctx,"update chichi_campaign_targets set state='sending',updated_at=? where id=? and state='pending'",now,target.ID);if e!=nil{return e};changed,e:=res.RowsAffected();if e!=nil||changed!=1{return e}
   delivery:=g.SendText(cfg.OutboundAuthorizedContext(ctx),m,text);var remote *string;if delivery.RemoteID!=""{remote=&delivery.RemoteID};end,cancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second);defer cancel();_,e=db.Exec(end,"update chichi_campaign_targets set state=?,remote_id=?,updated_at=? where id=? and state='sending'",delivery.State,remote,time.Now().UTC(),target.ID);return e
  });return e
 });if e!=nil{return e};_ =ok;return nil
}
