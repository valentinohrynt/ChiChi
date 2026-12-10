package internaldb
import(
 "context"
 "database/sql"
 "errors"
 "os"
 "path/filepath"
 "regexp"
 "strings"
 "time"
 "net"
 "net/url"
 "strconv"
 "github.com/joho/godotenv"
 mysql "github.com/go-sql-driver/mysql"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/stdlib"
 _ "modernc.org/sqlite"
 "go.laravel.com/db"
)
var namePattern=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,63}[.]sqlite$")
var ident=regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$")
type Candidate struct{
 Driver string `json:"driver"`;Host string `json:"host"`;Port int `json:"port"`;Database string `json:"database"`;Username string `json:"username"`;Password string `json:"password"`;TLS bool `json:"tls"`
}
func(c Candidate) Validate()error{
 if c.Driver=="sqlite"{if !namePattern.MatchString(c.Database){return errors.New("invalid SQLite destination filename")};return nil}
 if c.Driver!="mysql"&&c.Driver!="mariadb"&&c.Driver!="tidb"&&c.Driver!="postgres"{return errors.New("unsupported internal driver")}
 if c.Host==""||len(c.Host)>253||strings.ContainsAny(c.Host," /?#@\\\t\r\n")||c.Port<1||c.Port>65535||!ident.MatchString(c.Database)||c.Username==""||len(c.Username)>128||len(c.Password)>4096{return errors.New("invalid connection")}
 if !c.TLS&&(c.Host!="127.0.0.1"&&c.Host!="localhost"&&c.Host!="::1"||c.Driver=="tidb"){return errors.New("verified TLS required")}
 return nil
}
func(c Candidate) Test(ctx context.Context)error{
 if e:=c.Validate();e!=nil{return e}
 if c.Driver=="sqlite"{return nil}
 ctx,cancel:=context.WithTimeout(ctx,8*time.Second);defer cancel()
 var pool *sql.DB
 if c.Driver=="postgres"{
  mode:="verify-full";if !c.TLS{mode="disable"}
  u:=url.URL{Scheme:"postgres",User:url.UserPassword(c.Username,c.Password),Host:net.JoinHostPort(c.Host,strconv.Itoa(c.Port)),Path:"/"+c.Database,RawQuery:"sslmode="+mode+"&connect_timeout=5"}
  cfg,e:=pgx.ParseConfig(u.String());if e!=nil{return errors.New("invalid PostgreSQL connection")};pool=stdlib.OpenDB(*cfg)
 }else{
  cfg:=mysql.NewConfig();cfg.User=c.Username;cfg.Passwd=c.Password;cfg.DBName=c.Database;cfg.Net="tcp";cfg.Addr=net.JoinHostPort(c.Host,strconv.Itoa(c.Port));cfg.Timeout=5*time.Second;cfg.ReadTimeout=5*time.Second;cfg.WriteTimeout=5*time.Second
  if c.TLS{cfg.TLSConfig="true"}else{cfg.TLSConfig="false"}
  connector,e:=mysql.NewConnector(cfg);if e!=nil{return errors.New("invalid MySQL connection")};pool=sql.OpenDB(connector)
 }
 defer pool.Close();var n int;if e:=pool.QueryRowContext(ctx,"select 1").Scan(&n);e!=nil||n!=1{return errors.New("candidate connection failed")};return nil
}
// PrepareRelocation is an explicitly offline, non-activating SQLite copy.
// It uses VACUUM INTO for a consistent physical snapshot, then verifies the
// destination integrity. The existing database and .env are never modified.
func PrepareRelocation(ctx context.Context,base,name string)error{
 if !namePattern.MatchString(name){return errors.New("destination must be a new .sqlite basename")}
 envPath:=filepath.Join(base,".env");values,e:=godotenv.Read(envPath);if e!=nil{return errors.New("read .env first")}
 if !strings.HasPrefix(values["DATABASE_URL"],"sqlite:")||values["DATABASE_URL"]=="sqlite::memory:"||values["APP_KEY"]==""||values["CHICHI_GO_LIVE"]!="false"{return errors.New("requires file-backed SQLite, existing key and CHICHI_GO_LIVE=false")}
 if v:=os.Getenv("DATABASE_URL");v!=""&&v!=values["DATABASE_URL"]{return errors.New("external DATABASE_URL override not supported")}
 if v:=os.Getenv("CHICHI_GO_LIVE");v!=""&&v!="false"{return errors.New("live processing must be disabled")}
 // Never carry unresolved delivery/job states across an internal database switch.
 for _,q:=range []string{
  "select count(*) from chichi_messages where status in ('pending','ready','sending','manual_ready','human_pending','delivery_unknown')",
  "select count(*) from chichi_operator_media where status in ('queued','sending','delivery_unknown')",
  "select count(*) from chichi_social_actions where status in ('queued','sending','unknown')",
  "select count(*) from chichi_requests where status in ('processing','unknown')",
  "select count(*) from chichi_index_runs where status in ('queued','running')",
  "select count(*) from chichi_data_sources where status in ('queued','running')",
  "select count(*) from jobs",
 }{n,e:=db.SelectOne[int64](ctx,q);if e!=nil||n!=0{return errors.New("stop all services and resolve outstanding work before copying")}}
 dir:=filepath.Join(base,"storage","internal");if e=os.MkdirAll(dir,0700);e!=nil{return e}
 abs,e:=filepath.Abs(dir);if e!=nil{return e};resolved,e:=filepath.EvalSymlinks(abs);if e!=nil||resolved!=abs{return errors.New("destination directory may not be symlinked")}
 target:=filepath.Join(abs,name);next:=filepath.Join(base,".env.next")
 if _,e=os.Lstat(target);!os.IsNotExist(e){return errors.New("destination already exists or unavailable")}
 if _,e=os.Lstat(next);!os.IsNotExist(e){return errors.New(".env.next already exists; reconcile previous migration")}
 if _,e=db.Exec(ctx,"VACUUM INTO ?",target);e!=nil{return errors.New("SQLite copy failed")}
 ok:=false;defer func(){if !ok{_ = os.Remove(target)}}()
 if e=os.Chmod(target,0600);e!=nil{return e}
 slash:=filepath.ToSlash(target);if !strings.HasPrefix(slash,"/"){slash="/"+slash};u:=url.URL{Scheme:"file",Path:slash,RawQuery:"mode=ro"}
 copyDB,e:=sql.Open("sqlite",u.String());if e!=nil{return errors.New("copy cannot be opened")};defer copyDB.Close()
 var check string;if e=copyDB.QueryRowContext(ctx,"pragma integrity_check").Scan(&check);e!=nil||check!="ok"{return errors.New("copy integrity check failed")}
 for _,table:=range []string{"chichi_messages","chichi_offerings","chichi_knowledge","chichi_settings","chichi_data_sources","chichi_operators","chichi_legacy_keys","chichi_requests","chichi_social_actions","chichi_vectors"}{n,e:=db.SelectOne[int64](ctx,"select count(*) from "+table);if e!=nil{return e};var m int64;if e=copyDB.QueryRowContext(ctx,"select count(*) from "+table).Scan(&m);e!=nil||n!=m{return errors.New("copy row counts differ")}}
 raw,e:=os.ReadFile(envPath);if e!=nil{return e}
 lines:=strings.Split(strings.ReplaceAll(string(raw),"\r\n","\n"),"\n");changed:=0
 for i,line:=range lines{if strings.HasPrefix(strings.TrimSpace(line),"DATABASE_URL="){lines[i]="DATABASE_URL=sqlite:storage/internal/"+name;changed++}}
 if changed!=1{return errors.New("expected exactly one DATABASE_URL in .env")}
 // O_EXCL avoids overwriting a staged plan. No secrets are printed.
 file,e:=os.OpenFile(next,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{return e}
 data:=strings.Join(lines,"\n");if _,e=file.WriteString(data);e!=nil{file.Close();_ = os.Remove(next);return e};if e=file.Close();e!=nil{_ = os.Remove(next);return e}
 ok=true;return nil
}
