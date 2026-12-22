package operators
import("app/services/runtimeoptions";"context";"crypto/subtle";"errors";"net";"net/http";"strings";"regexp";"time";"golang.org/x/crypto/bcrypt";"go.laravel.com/db")
type Operator struct{Username,Role,PasswordHash string;Enabled bool}
var usernamePattern=regexp.MustCompile("^[A-Za-z0-9_.-]{1,64}$")
func ValidRole(role string)bool{switch role{case "viewer","support","catalog","publisher":return true};return false}
func Set(ctx context.Context,user,role,password string,disable bool)error{
 if !usernamePattern.MatchString(user)||!ValidRole(role){return errors.New("invalid username or role")}
 if disable{r,e:=db.Exec(ctx,"update chichi_operators set enabled=?,updated_at=? where username=?",false,time.Now().UTC(),user);if e!=nil{return e};n,e:=r.RowsAffected();if e!=nil||n!=1{return errors.New("operator unavailable")};return nil}
 if len(password)<16||len(password)>72{return errors.New("password must be 16–72 bytes")}
 hash,e:=bcrypt.GenerateFromPassword([]byte(password),12);if e!=nil{return e};now:=time.Now().UTC()
 _,e=db.Table("chichi_operators").Upsert(ctx,[]db.Values{{"username":user,"role":role,"password_hash":string(hash),"enabled":true,"created_at":now,"updated_at":now}},[]string{"username"},[]string{"role","password_hash","enabled","updated_at"});return e
}
func Authenticate(ctx context.Context,user,password string)string{
 if !usernamePattern.MatchString(user)||len(password)>72{return ""}
 rows,e:=db.Select[Operator](ctx,"select username,role,password_hash,enabled from chichi_operators where username=?",user)
 if e!=nil||len(rows)!=1||!rows[0].Enabled||!ValidRole(rows[0].Role)||bcrypt.CompareHashAndPassword([]byte(rows[0].PasswordHash),[]byte(password))!=nil{return ""};return rows[0].Role
}
type roleKey struct{}
func WithRole(ctx context.Context,role string)context.Context{return context.WithValue(ctx,roleKey{},role)}
func Role(ctx context.Context)string{r,_:=ctx.Value(roleKey{}).(string);return r}
var messagePath=regexp.MustCompile("^/admin/messages/[0-9]+$")
var attachmentPath=regexp.MustCompile("^/admin/messages/[0-9]+/attachment$")
var controlPath=regexp.MustCompile("^/admin/messages/[0-9]+/(control|media|action|retry)$")
func Allows(role,method,path string)bool{
 if role=="admin"{return true}
 if !ValidRole(role){return false}
 if method=="GET"&&(path=="/admin"||path=="/admin/"){return true}
 if (role=="viewer"||role=="support")&&method=="GET"&&(path=="/admin/crm"||path=="/admin/crm/advanced"||path=="/admin/analytics"){return true}
 if role=="support"&&method=="POST"&&(path=="/admin/crm"||path=="/admin/crm/feedback"||path=="/admin/crm/advanced"||path=="/admin/crm/copilot"||path=="/admin/evaluations/reviews"){return true}
 if role=="viewer"{return method=="GET"&&messagePath.MatchString(path)}
 if role=="support"{return method=="GET"&&(messagePath.MatchString(path)||attachmentPath.MatchString(path))||method=="POST"&&controlPath.MatchString(path)}
 if role=="catalog"{return method=="POST"&&(path=="/admin/catalog"||path=="/admin/catalog/image"||path=="/admin/indexing"||path=="/admin/retrieval")||method=="GET"&&path=="/admin/retrieval"}
 return role=="publisher"&&path=="/admin/social"&&(method=="GET"||method=="POST")
}

 // Optional trusted local reverse-proxy SSO. The proxy must strip inbound
 // identity headers and set the secret/verified subject after authentication.
func ProxyRole(ctx context.Context,r *http.Request)(string,string,bool){
 secret:=runtimeoptions.Get("CHICHI_SSO_PROXY_SECRET");if len(secret)<32{return "","",false}
 host,_,e:=net.SplitHostPort(r.RemoteAddr);if e!=nil||net.ParseIP(host)==nil||!net.ParseIP(host).IsLoopback(){return "","",false}
 key:=r.Header.Get("X-ChiChi-SSO-Proxy-Key");if subtle.ConstantTimeCompare([]byte(key),[]byte(secret))!=1{return "","",false}
 subject:=r.Header.Get("X-ChiChi-SSO-Subject");if !usernamePattern.MatchString(subject)||strings.TrimSpace(subject)!=subject{return "","",true}
 admin:=runtimeoptions.Get("CHICHI_SSO_ADMIN_SUBJECT");if admin!=""&&subject==admin{return subject,"admin",true}
 rows,e:=db.Select[Operator](ctx,"select username,role,enabled from chichi_operators where username=?",subject);if e!=nil||len(rows)!=1||!rows[0].Enabled||!ValidRole(rows[0].Role){return subject,"",true};return subject,rows[0].Role,true
}
