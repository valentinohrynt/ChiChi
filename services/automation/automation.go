package automation
import(
 "context"
 "encoding/json"
 "errors"
 "strings"
 "time"
 "app/services/crm"
 "app/services/integrations"
 "go.laravel.com/cache"
 "go.laravel.com/crypt"
 "go.laravel.com/db"
)
type Step struct{Action string `json:"action"`;Value string `json:"value"`}
type Rule struct{ID string `json:"id"`;Name string `json:"name"`;Enabled bool `json:"enabled"`;Trigger string `json:"trigger"`;Cron string `json:"cron,omitempty"`;Gateway string `json:"gateway"`;Media string `json:"media"`;Stage string `json:"stage"`;Label string `json:"label"`;Steps []Step `json:"steps"`;Start string `json:"start,omitempty"`;Nodes []Node `json:"nodes,omitempty"`}
type Row struct{ID string `json:"id"`;Revision string `json:"revision"`;Ciphertext string `json:"-"`;Enabled bool `json:"enabled"`;UpdatedAt time.Time `json:"-"`}
type Entry struct{Row;Rule Rule `json:"rule"`}
type Event struct{Key,Scope,Gateway,Media,Trigger,RuleID string}
type Run struct{RuleID string `json:"rule_id"`;State string `json:"state"`;CreatedAt time.Time `json:"created_at"`}
func(r Rule)Validate()error{
 if !integrations.IDPattern.MatchString(r.ID)||strings.TrimSpace(r.Name)==""||len(r.Name)>100||len(r.Gateway)>64||(len(r.Steps)==0&&len(r.Nodes)==0)||len(r.Steps)>6{return errors.New("invalid automation")}
 if r.Trigger!="incoming"&&r.Trigger!="delivered"&&r.Trigger!="daily"&&r.Trigger!="cron"{return errors.New("invalid trigger")};if r.Trigger=="cron"{if _,e:=parseCron(r.Cron);e!=nil{return e}}else if r.Cron!=""{return errors.New("cron expression requires cron trigger")}
 if r.Trigger!="incoming"&&r.Media!=""{return errors.New("media condition only supported on incoming events")};if r.Media!=""&&r.Media!="text"&&r.Media!="image"&&r.Media!="audio"&&r.Media!="document"&&r.Media!="video"{return errors.New("invalid media condition")}
 if r.Stage!=""&&!crm.ValidStage(r.Stage)||r.Label!=""&&!crm.ValidLabel(r.Label){return errors.New("invalid conditions")}
 if e:=r.validateGraph();e!=nil{return e}
 drafts:=0
 for _,s:=range r.AllSteps(){switch s.Action{case "add_label","remove_label":if !crm.ValidLabel(s.Value){return errors.New("invalid label")};case "set_stage":if !crm.ValidStage(s.Value){return errors.New("invalid stage")};case "assign_operator","assign_agent":if len(s.Value)>64{return errors.New("invalid assignment")};case "external_approval":drafts++;if drafts>1||(r.Trigger!="incoming"&&r.Trigger!="delivered"){return errors.New("one external approval per message workflow")};if _,e:=integrations.ParseDraft(s.Value);e!=nil{return e};case "hold":if s.Value!=""||r.Trigger!="incoming"{return errors.New("hold only supported for incoming messages")};default:return errors.New("invalid action")}}
 return nil
}
func Entries(ctx context.Context)([]Entry,error){rows,e:=db.Select[Row](ctx,"select id,revision,ciphertext,enabled,updated_at from chichi_automation_rules order by id limit 32");if e!=nil{return nil,e};out:=[]Entry{};for _,r:=range rows{var v Rule;raw,e:=crypt.DecryptString(ctx,r.Ciphertext);if e!=nil{return nil,e};if e=json.Unmarshal([]byte(raw),&v);e!=nil{return nil,e};out=append(out,Entry{r,v})};return out,nil}
func Save(ctx context.Context,r Rule,revision string)error{
 if e:=r.Validate();e!=nil{return e}
 acquired,e:=cache.Lock("chichi:automation-rules",15*time.Second).Run(ctx,func(ctx context.Context)error{
  rows,e:=db.Select[Row](ctx,"select id,revision,ciphertext,enabled,updated_at from chichi_automation_rules where id=?",r.ID);if e!=nil{return e};if len(rows)==0&&revision!=""||len(rows)==1&&rows[0].Revision!=revision{return errors.New("stale automation revision")}
  if len(rows)==0{n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_automation_rules");if e!=nil{return e};if n>=32{return errors.New("automation limit reached")}}
  raw,e:=json.Marshal(r);if e!=nil{return e};sealed,e:=crypt.EncryptString(ctx,string(raw));if e!=nil{return e};rev,e:=integrations.NewID();if e!=nil{return e};now:=time.Now().UTC()
  if len(rows)==0{_,e=db.Exec(ctx,"insert into chichi_automation_rules (id,revision,ciphertext,enabled,created_at,updated_at) values (?,?,?,?,?,?)",r.ID,rev,sealed,r.Enabled,now,now);return e}
  res,e:=db.Exec(ctx,"update chichi_automation_rules set revision=?,ciphertext=?,enabled=?,updated_at=? where id=? and revision=?",rev,sealed,r.Enabled,now,r.ID,revision);if e!=nil{return e};n,e:=res.RowsAffected();if e!=nil||n!=1{return errors.New("stale automation revision")};return nil
 });if e!=nil{return e};if !acquired{return errors.New("automation busy")};return nil
}
func matches(r Rule,ev Event,c crm.Contact)bool{media:=ev.Media;if media==""{media="text"};return r.Enabled&&r.Trigger==ev.Trigger&&(r.Gateway==""||r.Gateway==ev.Gateway)&&(r.Media==""||r.Media==media)&&(r.Stage==""||r.Stage==c.Stage)&&(r.Label==""||crm.HasLabel(c,r.Label))}
func apply(r Rule,c crm.Contact)(crm.Profile,string,string,bool){
 p:=c.Profile;stage,owner,hold:=c.Stage,crm.Assigned(c),false
 for _,s:=range r.Steps{switch s.Action{case "add_label":found:=false;for _,l:=range p.Labels{if l==s.Value{found=true}};if !found&&len(p.Labels)<20{p.Labels=append(p.Labels,s.Value)}
 case "remove_label":ls:=[]string{};for _,l:=range p.Labels{if l!=s.Value{ls=append(ls,l)}};p.Labels=ls
 case "set_stage":stage=s.Value;case "assign_operator":owner=s.Value;case "assign_agent":p.Agent=s.Value;case "hold":hold=true}}
 return p,stage,owner,hold
}
// Caller owns the conversation lock. Each local transition and its ledger
// commit atomically. No outbound messages or external tools are run here.
func Execute(ctx context.Context,ev Event)(bool,error){
 rules,e:=Entries(ctx);if e!=nil{return false,e};hold:=false
 for _,entry:=range rules{r:=entry.Rule;if !entry.Enabled||r.Trigger!=ev.Trigger||ev.RuleID!=""&&ev.RuleID!=r.ID{continue};id:=integrations.Digest(ev.Key+"|"+r.ID)
  e=db.Transaction(ctx,func(ctx context.Context)error{
   n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_automation_runs where id=?",id);if e!=nil||n>0{return e}
   c,e:=crm.Get(ctx,ev.Scope);if e!=nil{return e};if c.Scope==""{return nil}
   state:="skipped";if matches(r,ev,c){p,stage,owner,stop,path:=r.Evaluate(c,ev);if e=crm.Update(ctx,c,p,stage,owner);e!=nil{if errors.Is(e,crm.ErrAssigneeUnavailable){_,e=db.Exec(ctx,"insert into chichi_automation_runs (id,rule_id,event_key,scope,state,created_at) values (?,?,?,?,?,?)",id,r.ID,ev.Key,ev.Scope,"failed",time.Now().UTC());return e};return e};if stop{now:=time.Now().UTC();if _,e=db.Table("chichi_controls").Upsert(ctx,[]db.Values{{"scope":ev.Scope,"paused":true,"created_at":now,"updated_at":now}},[]string{"scope"},[]string{"paused","updated_at"});e!=nil{return e};hold=true};state="applied";for _,step:=range r.executedSteps(path){if step.Action=="external_approval"{draft,e:=integrations.ParseDraft(step.Value);if e!=nil{state="partial";continue};e=integrations.StageAutomation(ctx,draft,ev.Key,ev.Scope,r.ID,entry.Revision);if errors.Is(e,integrations.ErrDraftUnavailable){state="partial"}else if e!=nil{return e}}}}
   _,e=db.Exec(ctx,"insert into chichi_automation_runs (id,rule_id,event_key,scope,state,created_at) values (?,?,?,?,?,?)",id,r.ID,ev.Key,ev.Scope,state,time.Now().UTC());return e
  });if e!=nil{return hold,e}
 };return hold,nil
}
func Recent(ctx context.Context)([]Run,error){return db.Select[Run](ctx,"select rule_id,state,created_at from chichi_automation_runs order by created_at desc limit 100")}
type candidate struct{Scope,GatewayID,EventKey string;ID int64}
func Schedule(ctx context.Context)error{
 rules,e:=Entries(ctx);if e!=nil{return e};now:=time.Now().UTC()
 // Replay only local idempotent delivered/daily automation. No gateway send.
 remaining:=32
 for _,entry:=range rules{if remaining<=0{break};r:=entry.Rule;if !entry.Enabled||r.Trigger=="incoming"{continue}
 var rows []candidate;slot:=time.Date(now.Year(),now.Month(),now.Day(),0,0,0,0,time.UTC);if r.Trigger=="cron"{spec,e:=parseCron(r.Cron);if e!=nil{return e};slot=spec.latest(now,entry.UpdatedAt);if slot.IsZero(){continue}}
 if r.Trigger=="delivered"{start:=now.Add(-24*time.Hour);if entry.UpdatedAt.After(start){start=entry.UpdatedAt};rows,e=db.Select[candidate](ctx,"select m.scope,m.gateway_id,m.event_key,m.id from chichi_messages m where m.status='sent' and m.created_at>=? and not exists (select 1 from chichi_automation_runs a where a.rule_id=? and a.event_key=m.event_key) order by m.id limit 5",start,r.ID)}else{
  // A daily rule processes up to 20 previously unprocessed contacts per tick.
  rows,e=db.Select[candidate](ctx,"select c.scope,c.gateway_id from chichi_contacts c where not exists (select 1 from chichi_automation_runs a where a.rule_id=? and a.scope=c.scope and a.created_at>=?) order by c.scope limit 5",r.ID,slot)
 };if e!=nil{return e}
 for _,v:=range rows{if remaining<=0{break};remaining--;key:=v.EventKey;if r.Trigger=="daily"||r.Trigger=="cron"{key=integrations.Digest(r.Trigger+"|"+slot.Format(time.RFC3339)+"|"+v.Scope)}
  _,e=cache.Lock("chichi:conversation:"+v.Scope,30*time.Second).Run(ctx,func(ctx context.Context)error{_,e:=Execute(ctx,Event{Key:key,Scope:v.Scope,Gateway:v.GatewayID,Trigger:r.Trigger,RuleID:r.ID});return e});if e!=nil{return e}}
 };return nil
}

func(r Rule) executedSteps(path []string)[]Step{if len(r.Nodes)==0{return r.Steps};out:=[]Step{};for _,id:=range path{for _,n:=range r.Nodes{if n.ID==id&&n.Kind=="action"{out=append(out,Step{n.Action,n.Value})}}};return out}
func Authorizes(ctx context.Context,a integrations.Action)bool{
 if a.OriginRevision==nil||!strings.HasPrefix(a.AgentID,"automation:"){return false};ruleID:=strings.TrimPrefix(a.AgentID,"automation:");entries,e:=Entries(ctx);if e!=nil{return false}
 for _,v:=range entries{if v.ID!=ruleID||v.Revision!=*a.OriginRevision||!v.Enabled||!v.Rule.Enabled{continue};for _,s:=range v.Rule.AllSteps(){if s.Action=="external_approval"{d,e:=integrations.ParseDraft(s.Value);if e==nil&&d.Tool==a.ToolID{n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_automation_runs where rule_id=? and event_key=? and scope=? and state in ('applied','partial')",ruleID,a.EventKey,a.Scope);return e==nil&&n==1}}}}
 return false
}
