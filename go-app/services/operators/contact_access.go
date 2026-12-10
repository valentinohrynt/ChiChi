package operators
import("app/services/runtimeoptions";"context";"errors";"strings";"time";"app/services/integrations";"go.laravel.com/cache";"go.laravel.com/db")
type userKey struct{}
func WithUser(ctx context.Context,user string)context.Context{return context.WithValue(ctx,userKey{},user)}
func Username(ctx context.Context)string{v,_:=ctx.Value(userKey{}).(string);return v}
func Scoped(ctx context.Context)bool{return runtimeoptions.Get("CHICHI_CONTACT_ACL")=="true"&&(Role(ctx)=="support"||Role(ctx)=="viewer")}
func ScopePredicate(alias string,user string)(string,[]any){
 // Alias is a fixed internal SQL identifier, not request input.
 return "("+alias+".scope in (select scope from chichi_contacts where assignee=?) or "+alias+".scope in (select ct.scope from chichi_contact_teams ct join chichi_team_members tm on ct.team_id=tm.team_id where tm.username=?))",[]any{user,user}
}
func CanScope(ctx context.Context,scope string)bool{
 if !Scoped(ctx){return true};if len(scope)!=64||Username(ctx)==""{return false}
 q,args:=ScopePredicate("c",Username(ctx));n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_contacts c where c.scope=? and "+q,append([]any{scope},args...)...);return e==nil&&n==1
}
func CanMessage(ctx context.Context,id int64)bool{
 if !Scoped(ctx){return true};if id<=0||Username(ctx)==""{return false};q,args:=ScopePredicate("m",Username(ctx));n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_messages m where id=? and status!='erased' and "+q,append([]any{id},args...)...);return e==nil&&n==1
}
type Team struct{ID string `json:"id"`;Name string `json:"name"`;Revision string `json:"revision"`;Members []string `json:"members"`}
type TeamAssignment struct{Scope string `json:"scope"`;TeamID string `json:"team_id"`}
func Teams(ctx context.Context)([]Team,error){
 rows,e:=db.Select[Team](ctx,"select id,name,revision from chichi_teams order by name limit 64");if e!=nil{return nil,e};for i:=range rows{m,e:=db.Select[struct{Username string}](ctx,"select username from chichi_team_members where team_id=? order by username",rows[i].ID);if e!=nil{return nil,e};rows[i].Members=[]string{};for _,v:=range m{rows[i].Members=append(rows[i].Members,v.Username)}};return rows,nil
}
func SaveTeam(ctx context.Context,t Team)error{
 if !integrations.IDPattern.MatchString(t.ID)||strings.TrimSpace(t.Name)==""||len(t.Name)>100||len(t.Members)>64{return errors.New("invalid team")}
 acquired,e:=cache.Lock("chichi:teams",20*time.Second).Run(ctx,func(ctx context.Context)error{
  current,e:=db.Select[Team](ctx,"select id,name,revision from chichi_teams where id=?",t.ID);if e!=nil{return e};if len(current)==0&&t.Revision!=""||len(current)==1&&current[0].Revision!=t.Revision{return errors.New("stale team revision")};if len(current)==0{n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_teams");if e!=nil{return e};if n>=64{return errors.New("team limit reached")}}
  seen:=map[string]bool{};for _,u:=range t.Members{if !usernamePattern.MatchString(u)||seen[u]{return errors.New("invalid team member")};seen[u]=true;n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_operators where username=? and enabled=? and role in ('support','viewer')",u,true);if e!=nil{return e};if n!=1{return errors.New("member unavailable")}}
  rev,e:=integrations.NewID();if e!=nil{return e};now:=time.Now().UTC();return db.Transaction(ctx,func(ctx context.Context)error{if len(current)==0{if _,e=db.Exec(ctx,"insert into chichi_teams (id,name,revision,created_at,updated_at) values (?,?,?,?,?)",t.ID,t.Name,rev,now,now);e!=nil{return e}}else{if _,e=db.Exec(ctx,"update chichi_teams set name=?,revision=?,updated_at=? where id=?",t.Name,rev,now,t.ID);e!=nil{return e}}
   if _,e=db.Exec(ctx,"delete from chichi_team_members where team_id=?",t.ID);e!=nil{return e};for _,u:=range t.Members{if _,e=db.Exec(ctx,"insert into chichi_team_members (id,team_id,username) values (?,?,?)",integrations.Digest(t.ID+"|"+u),t.ID,u);e!=nil{return e}};return nil})
 });if e!=nil{return e};if !acquired{return errors.New("team store busy")};return nil
}
func SetContactTeam(ctx context.Context,scope,team string)error{
 if len(scope)!=64||team!=""&&!integrations.IDPattern.MatchString(team){return errors.New("invalid team assignment")}
 acquired,e:=cache.Lock("chichi:conversation:"+scope,30*time.Second).Run(ctx,func(ctx context.Context)error{
  n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_contacts where scope=?",scope);if e!=nil{return e};if n!=1{return errors.New("save contact first")}
  if team==""{_,e=db.Exec(ctx,"delete from chichi_contact_teams where scope=?",scope);return e};n,e=db.SelectOne[int64](ctx,"select count(*) from chichi_teams where id=?",team);if e!=nil{return e};if n!=1{return errors.New("team unavailable")}
  _,e=db.Table("chichi_contact_teams").Upsert(ctx,[]db.Values{{"scope":scope,"team_id":team}},[]string{"scope"},[]string{"team_id"});return e
 });if e!=nil{return e};if !acquired{return errors.New("conversation busy")};return nil
}
