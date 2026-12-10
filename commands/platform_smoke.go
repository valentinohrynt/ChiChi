package commands
import("context";"errors";"flag";"strings";"time";"app/services";"app/services/agent";"app/services/analytics";"app/services/automation";"app/services/crm";"app/services/integrations";"go.laravel.com/console";"go.laravel.com/db";"go.laravel.com/crypt")
type PlatformSmoke struct{confirmed bool}
func(*PlatformSmoke)Name()string{return "chichi:platform-smoke"}
func(*PlatformSmoke)Description()string{return "Verify platform persistence in a disposable sandbox database, no external calls"}
func(c *PlatformSmoke)Flags(f *flag.FlagSet){f.BoolVar(&c.confirmed,"confirm-disposable-db",false,"Confirm disposable database")}
func(c *PlatformSmoke)Run(ctx context.Context,out *console.Console)error{
 if !c.confirmed||services.From(ctx).LiveEnabled{return errors.New("disposable non-live database required")}
 for _,table:=range []string{"chichi_custom_tools","chichi_contacts","chichi_automation_rules","chichi_messages","chichi_tool_actions"}{n,e:=db.SelectOne[int64](ctx,"select count(*) from "+table);if e!=nil{return e};if n!=0{return errors.New("platform store not empty")}}
 t:=integrations.Tool{ID:"qa_stock",Description:"Synthetic stock",Kind:"get",Endpoint:"https://example.com/stock",Token:"synthetic-secret",Parameters:[]integrations.Parameter{{Name:"sku",Type:"string"}},Output:[]string{"stock"},Enabled:true}
 if e:=integrations.Save(ctx,t,"");e!=nil{return e};entries,e:=integrations.Entries(ctx);if e!=nil{return e};if len(entries)!=1||entries[0].Tool.Token!=""||!entries[0].Tool.HasToken{return errors.New("tool secret redaction failed")}
 assigned,e:=integrations.Assigned(ctx,[]string{t.ID},false);if e!=nil{return e};if len(assigned)!=1||assigned[0].Revision!=entries[0].Revision{return errors.New("tool revision missing")}
 if e=integrations.Save(ctx,t,"stale");e==nil{return errors.New("stale revision accepted")}
 s,rev,e:=agent.LoadStudio(ctx);if e!=nil{return e};if len(s.Agents)!=0{return errors.New("studio must be unassigned")};s=agent.StudioConfig{Default:"qa",Agents:[]agent.Profile{{ID:"qa",Name:"QA",CustomTools:[]string{t.ID}}}}
 if e=agent.SaveStudio(ctx,s,rev);e!=nil{return e}
 now:=time.Now().UTC();scope:=strings.Repeat("a",64);event:=strings.Repeat("b",64);payload,e:=crypt.EncryptString(ctx,"{}");if e!=nil{return e}
 if _,e=db.Exec(ctx,"insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,status,created_at,updated_at) values (?,?,?,?,?,?,?,?)",event,scope,"qa",strings.Repeat("c",64),payload,"pending",now,now);e!=nil{return e}
 if e=crm.Ensure(ctx,scope,"qa");e!=nil{return e};contact,e:=crm.Get(ctx,scope);if e!=nil{return e};if contact.Scope!=scope{return errors.New("contact missing")}
 if e=crm.Save(ctx,scope,contact.Revision,crm.Profile{Name:"QA contact",Notes:"synthetic",Labels:[]string{"initial"}},"new","");e!=nil{return e}
 rule:=automation.Rule{ID:"qa_rule",Name:"QA rule",Enabled:true,Trigger:"incoming",Gateway:"qa",Start:"check",Nodes:[]automation.Node{{ID:"check",Kind:"condition",Action:"label",Value:"initial",Yes:"label",No:"stop"},{ID:"label",Kind:"action",Action:"add_label",Value:"VIP",Next:"stage"},{ID:"stage",Kind:"action",Action:"set_stage",Value:"lead"},{ID:"stop",Kind:"end"}}}
 if e=automation.Save(ctx,rule,"");e!=nil{return e};ev:=automation.Event{Key:event,Scope:scope,Gateway:"qa",Trigger:"incoming"}
 for i:=0;i<2;i++{if _,e=automation.Execute(ctx,ev);e!=nil{return e}}
 contact,e=crm.Get(ctx,scope);if e!=nil{return e};if contact.Stage!="lead"||!crm.HasLabel(contact,"VIP")||len(contact.Profile.Labels)!=2{return errors.New("automation state failed")}
 runs,e:=automation.Recent(ctx);if e!=nil{return e};if len(runs)!=1||runs[0].State!="applied"{return errors.New("automation deduplication failed")}
 t2:=integrations.Tool{ID:"qa_action",Description:"Synthetic action",Kind:"post_approval",Endpoint:"https://example.com/action",Enabled:true,Parameters:[]integrations.Parameter{{Name:"sku",Type:"string"}}}
 if e=integrations.Save(ctx,t2,"");e!=nil{return e};for i:=0;i<2;i++{if _,e=integrations.Execute(ctx,t2.ID,[]byte(`{"sku":"QA"}`),integrations.Scope{EventKey:event,Scope:scope,AgentID:"qa"},true);e!=nil{return e}}
 actions,e:=integrations.Actions(ctx);if e!=nil{return e};if len(actions)!=1||actions[0].State!="pending"{return errors.New("approval dedupe failed")}
 if e=integrations.Review(ctx,actions[0].ID,"reject",func(context.Context,integrations.Action)bool{return false});e!=nil{return e}
 if _,e=db.Exec(ctx,"update chichi_messages set status='sent' where event_key=?",event);e!=nil{return e};messageID,e:=db.SelectOne[int64](ctx,"select id from chichi_messages where event_key=?",event);if e!=nil{return e}
 token,e:=crm.IssueFeedback(ctx,messageID);if e!=nil{return e};if e=crm.SubmitFeedback(ctx,token,5);e!=nil{return e};if e=crm.SubmitFeedback(ctx,token,1);e==nil{return errors.New("feedback replay accepted")}
 report,e:=analytics.Build(ctx,7);if e!=nil{return e};if report.Conversations!=1||len(report.Daily)!=7||len(report.Automations)!=1||report.CSAT.Responses!=1||report.CSAT.Satisfied!=1||len(report.Transitions)!=1{return errors.New("analytics failed")}
 out.Successf("Platform persistence, redaction, CRM, automation idempotency, approval and analytics verified.");return nil
}
