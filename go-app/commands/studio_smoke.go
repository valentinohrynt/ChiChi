package commands
import(
 "context"
 "errors"
 "flag"
 "strings"
 "app/services"
 "app/services/agent"
 "go.laravel.com/console"
 "go.laravel.com/db"
)
type StudioSmoke struct{confirmed bool}
func(*StudioSmoke)Name()string{return "chichi:agent-smoke"}
func(*StudioSmoke)Description()string{return "Test agent settings and document retrieval on a disposable empty sandbox database (no external calls)"}
func(c *StudioSmoke)Flags(f *flag.FlagSet){f.BoolVar(&c.confirmed,"confirm-disposable-db",false,"Confirm this is a disposable empty sandbox database")}
func(c *StudioSmoke)Run(ctx context.Context,out *console.Console)error{
 if !c.confirmed||services.From(ctx).LiveEnabled{return errors.New("requires disposable database and disabled live messaging")}
 s,rev,e:=agent.LoadStudio(ctx);if e!=nil{return e}
 docs,e:=agent.ListDocuments(ctx);if e!=nil{return e}
 if rev!="env"||len(s.Agents)!=0||len(docs)!=0{return errors.New("agent store not empty")}
 n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_messages");if e!=nil||n!=0{return errors.New("message store not empty")}
 // This deliberately uses synthetic credentials, no provider or gateway request.
 a,e:=agent.SaveDocument(ctx,"QA warranty",strings.Repeat("neutral paragraph ",2000)+" Warranty replacement requires receipt.");if e!=nil{return e}
 b,e:=agent.SaveDocument(ctx,"QA unrelated","Private test document sentinel.");if e!=nil{return e}
 s=agent.StudioConfig{Default:"primary",Agents:[]agent.Profile{{ID:"primary",Name:"Primary",Provider:"openrouter",Model:"vendor/test",Key:"synthetic-test-key",Documents:[]string{a},Delegates:[]string{"support"}},{ID:"support",Name:"Support",Documents:[]string{b}}}}
 if e=agent.SaveStudio(ctx,s,rev);e!=nil{return e}
 current,rev,e:=agent.LoadStudio(ctx);if e!=nil{return e}
 if current.Public().Agents[0].Key!=""||!current.Public().Agents[0].HasKey||current.Select("wa").Current.ID!="primary"{return errors.New("agent routing or secret redaction failed")}
 answer,refs,e:=agent.SearchDocuments(ctx,[]string{a},"warranty replacement");if e!=nil{return e};if len(refs)==0||!strings.Contains(answer,"Warranty replacement requires receipt")||strings.Contains(answer,"sentinel"){return errors.New("document retrieval failed")}
 answer,refs,e=agent.SearchDocuments(ctx,[]string{a},"sentinel");if e!=nil||len(refs)!=0||strings.Contains(answer,"Private test"){return errors.New("document scope failed")}
 if e=agent.DeleteDocument(ctx,a);e==nil{return errors.New("assigned document deletion was accepted")}
 oldRev:=rev;current.Agents[0].Instructions="revision 2";if e=agent.SaveStudio(ctx,current,rev);e!=nil{return e}
 if e=agent.SaveStudio(ctx,current,oldRev);e==nil{return errors.New("stale revision accepted")}
 old,e:=agent.ReadStudioRevision(ctx,oldRev);if e!=nil||old.Agents[0].Key!=""||old.Agents[0].Instructions!=""{return errors.New("historical revision or key redaction failed")}
 // Reset to unassigned, then delete synthetic documents. Keep revision audit
 // only in this disposable CI database.
 _,rev,e=agent.LoadStudio(ctx);if e!=nil{return e};if e=agent.SaveStudio(ctx,agent.StudioConfig{},rev);e!=nil{return e}
 if e=agent.DeleteDocument(ctx,a);e!=nil{return e};if e=agent.DeleteDocument(ctx,b);e!=nil{return e}
 out.Successf("Agent Studio persistence, scoped RAG, key redaction and revisions verified.")
 return nil
}
