package integrations
import("context";"encoding/json";"errors";"time";"go.laravel.com/crypt";"go.laravel.com/db")
var ErrDraftUnavailable=errors.New("configured external action unavailable")
type DraftConfig struct{Tool string `json:"tool"`;Arguments json.RawMessage `json:"arguments"`}
func ParseDraft(raw string)(DraftConfig,error){var d DraftConfig;if len(raw)>8000||json.Unmarshal([]byte(raw),&d)!=nil||!IDPattern.MatchString(d.Tool)||len(d.Arguments)==0{return d,ErrDraftUnavailable};return d,nil}
func ValidateDraft(ctx context.Context,d DraftConfig)(Entry,error){entry,e:=get(ctx,d.Tool);if e!=nil{return entry,ErrDraftUnavailable};if !entry.Enabled||!entry.Tool.Enabled||(entry.Tool.Kind!="post_approval"&&entry.Tool.Kind!="mcp_approval"){return entry,ErrDraftUnavailable};if _,e=entry.Tool.Args(d.Arguments);e!=nil{return entry,ErrDraftUnavailable};return entry,nil}
func StageAutomation(ctx context.Context,d DraftConfig,event,scope,rule,revision string)error{
 t,e:=ValidateDraft(ctx,d);if e!=nil{return e};args,e:=t.Tool.Args(d.Arguments);if e!=nil{return ErrDraftUnavailable};raw,e:=json.Marshal(args);if e!=nil{return e}
 id:=Digest("automation|"+event+"|"+rule+"|"+t.ID+"|"+string(raw));sealed,e:=crypt.EncryptString(ctx,string(raw));if e!=nil{return e};now:=time.Now().UTC()
 _,e=db.Table("chichi_tool_actions").Upsert(ctx,[]db.Values{{"id":id,"event_key":event,"scope":scope,"tool_id":t.ID,"revision":t.Revision,"agent_id":"automation:"+rule,"origin_revision":revision,"state":"pending","ciphertext":sealed,"created_at":now,"updated_at":now}},[]string{"id"},[]string{"id"});return e
}
