package workspacedirectory
import("app/services/runtimeoptions";"encoding/json";"errors";"net/url";"strings")
type Entry struct{Name string `json:"name"`;URL string `json:"url"`}
func Parse(raw string)([]Entry,error){
 out:=[]Entry{};if raw==""{return out,nil};if len(raw)>16000||json.Unmarshal([]byte(raw),&out)!=nil||len(out)>32{return nil,errors.New("invalid workspace directory")};seen:=map[string]bool{}
 for i:=range out{v:=&out[i];u,e:=url.Parse(v.URL);if e!=nil||u.Hostname()==""||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||(u.Scheme!="https"&&!(u.Scheme=="http"&&(u.Hostname()=="127.0.0.1"||u.Hostname()=="localhost")))||strings.TrimSpace(v.Name)==""||len(v.Name)>100||len(v.URL)>500||seen[v.Name]{return nil,errors.New("invalid workspace link")};if u.Path!=""&&u.Path!="/"&&u.Path!="/admin"{return nil,errors.New("workspace URL must be origin or /admin")};u.Path="/admin";v.URL=u.String();seen[v.Name]=true};return out,nil
}
func Load()([]Entry,error){return Parse(runtimeoptions.Get("CHICHI_WORKSPACE_DIRECTORY"))}
