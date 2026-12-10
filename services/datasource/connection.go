package datasource
import(
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "net"
 "net/url"
 "os"
 "path/filepath"
 "regexp"
 "strconv"
 "strings"
 "time"
 mysql "github.com/go-sql-driver/mysql"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/stdlib"
 _ "modernc.org/sqlite"
 _ "github.com/microsoft/go-mssqldb"
 oracle "github.com/sijms/go-ora/v2"
 "app/services/catalog"
)
type Config struct{
 Private *PrivatePolicy `json:"private,omitempty"`
 Driver string `json:"driver"`
 Host string `json:"host"`
 Port int `json:"port"`
 Database string `json:"database"`
 Schema string `json:"schema"`
 Username string `json:"username"`
 Password string `json:"password"`
 TLS bool `json:"tls"`
 View string `json:"view"`
 ImageOrigin string `json:"image_origin"`
 Mapping Mapping `json:"mapping"`
 Approved bool `json:"approved"`
 Enabled bool `json:"enabled"`
 Interval int `json:"interval"`
}
type Mapping struct{Image string `json:"image"`;SKU string `json:"sku"`;Name string `json:"name"`;Category string `json:"category"`;Description string `json:"description"`;Price string `json:"price"`;Stock string `json:"stock"`;Currency string `json:"currency"`;Kind string `json:"kind"`;DefaultCurrency string `json:"default_currency"`;DefaultCategory string `json:"default_category"`}
type Column struct{Name string `json:"name"`;Type string `json:"type"`}
type View struct{Name string `json:"name"`;Columns []Column `json:"columns"`}
var ident=regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]{0,62}$")
var sourceID=regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,63}$")
var filename=regexp.MustCompile("^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,100}[.](db|sqlite|sqlite3)$")
var currency=regexp.MustCompile("^[A-Z]{3}$")
func(c Config) Validate()error{
 if c.Driver!="mysql"&&c.Driver!="mariadb"&&c.Driver!="tidb"&&c.Driver!="postgres"&&c.Driver!="sqlite"&&c.Driver!="rest"&&c.Driver!="oracle"&&c.Driver!="sqlserver"{return errors.New("unsupported driver")}
 if c.Driver=="rest"{if e:=c.validateREST();e!=nil{return e}}else if c.Driver=="sqlite"{if !filename.MatchString(c.Database)||c.Host!=""||c.Username!=""||c.Password!=""{return errors.New("invalid SQLite file")}}else{
  if c.Host==""||len(c.Host)>253||strings.ContainsAny(c.Host," /?#@\\\t\r\n")||c.Port<1||c.Port>65535||(!ident.MatchString(c.Database)&&!(c.Driver=="oracle"&&oracleService.MatchString(c.Database)))||c.Username==""||len(c.Username)>128||len(c.Password)>4096{return errors.New("invalid database connection")}
  if !c.TLS&&c.Host!="localhost"&&c.Host!="127.0.0.1"&&c.Host!="::1"{return errors.New("TLS required for remote connection")}
  if (c.Driver=="tidb"||c.Driver=="oracle"||c.Driver=="sqlserver")&&!c.TLS{return errors.New("driver requires verified TLS")}
  if (c.Driver=="postgres"||c.Driver=="oracle"||c.Driver=="sqlserver")&&!ident.MatchString(c.Schema){return errors.New("invalid schema")}
 }
 if c.Private!=nil{return c.validatePrivate()}
 if c.Mapping.Image!=""&&c.ImageOrigin!=""&&!validOrigin(c.ImageOrigin){return errors.New("invalid image origin")}
 if c.Interval!=0&&(c.Interval<5||c.Interval>1440){return errors.New("interval must be 5–1440 minutes")}
 if c.Enabled&&!c.Approved{return errors.New("public view approval required")}
 if c.Approved||c.Enabled{
  m:=c.Mapping;if !ident.MatchString(c.View)||!ident.MatchString(m.SKU)||!ident.MatchString(m.Name)||!currency.MatchString(m.DefaultCurrency)||len(m.DefaultCategory)>255||strings.TrimSpace(m.DefaultCategory)==""{return errors.New("required catalog mapping missing")}
  for _,v:=range []string{m.Category,m.Description,m.Price,m.Stock,m.Currency,m.Kind,m.Image}{if v!=""&&!ident.MatchString(v){return errors.New("invalid mapped column")}}
 }
 return nil
}
func(c Config) open()(*sql.DB,error){
 if e:=c.Validate();e!=nil{return nil,e}
 var pool *sql.DB
 if c.Driver=="oracle"{
  dsn:=oracle.BuildUrl(c.Host,c.Port,c.Database,c.Username,c.Password,map[string]string{"SSL":"TRUE","SSL VERIFY":"TRUE","CONNECT TIMEOUT":"5","TIMEOUT":"15"})
  p,e:=sql.Open("oracle",dsn);if e!=nil{return nil,errors.New("Oracle configuration invalid")};pool=p
 }else if c.Driver=="sqlserver"{
  u:=url.URL{Scheme:"sqlserver",User:url.UserPassword(c.Username,c.Password),Host:net.JoinHostPort(c.Host,strconv.Itoa(c.Port)),RawQuery:url.Values{"database":{c.Database},"encrypt":{"true"},"TrustServerCertificate":{"false"},"connection timeout":{"5"}}.Encode()}
  p,e:=sql.Open("sqlserver",u.String());if e!=nil{return nil,errors.New("SQL Server configuration invalid")};pool=p
 }else if c.Driver=="sqlite"{
  root,e:=filepath.Abs(filepath.Join("storage","imports"));if e!=nil{return nil,e}
  root,e=filepath.EvalSymlinks(root);if e!=nil{return nil,errors.New("storage/imports not found")}
  path,e:=filepath.EvalSymlinks(filepath.Join(root,c.Database));if e!=nil{return nil,errors.New("source file not found")}
  rel,e:=filepath.Rel(root,path);if e!=nil||rel!=c.Database{return nil,errors.New("source file must not be a symlink")}
  info,e:=os.Stat(path);if e!=nil||!info.Mode().IsRegular(){return nil,errors.New("invalid source file")}
  slash:=filepath.ToSlash(path);if !strings.HasPrefix(slash,"/"){slash="/"+slash}
  u:=url.URL{Scheme:"file",Path:slash,RawQuery:"mode=ro&_pragma=query_only(1)&_pragma=trusted_schema(0)&_dqs=0"}
  pool,e=sql.Open("sqlite",u.String());if e!=nil{return nil,errors.New("SQLite open failed")}
 }else if c.Driver=="postgres"{
  mode:="verify-full";if !c.TLS{mode="disable"}
  u:=url.URL{Scheme:"postgres",User:url.UserPassword(c.Username,c.Password),Host:net.JoinHostPort(c.Host,strconv.Itoa(c.Port)),Path:"/"+c.Database,RawQuery:"sslmode="+mode+"&connect_timeout=5"}
  cfg,e:=pgx.ParseConfig(u.String());if e!=nil{return nil,errors.New("PostgreSQL configuration invalid")}
  cfg.RuntimeParams["default_transaction_read_only"]="on";cfg.RuntimeParams["statement_timeout"]="15000";pool=stdlib.OpenDB(*cfg)
 }else{
  cfg:=mysql.NewConfig();cfg.User=c.Username;cfg.Passwd=c.Password;cfg.Net="tcp";cfg.Addr=net.JoinHostPort(c.Host,strconv.Itoa(c.Port));cfg.DBName=c.Database;cfg.Timeout=5*time.Second;cfg.ReadTimeout=15*time.Second;cfg.WriteTimeout=5*time.Second
  if c.TLS{cfg.TLSConfig="true"}else{cfg.TLSConfig="false"}
  connector,e:=mysql.NewConnector(cfg);if e!=nil{return nil,errors.New("MySQL configuration invalid")};pool=sql.OpenDB(connector)
 }
 pool.SetMaxOpenConns(1);pool.SetMaxIdleConns(0);return pool,nil
}
func(c Config) quote(s string)string{if c.Driver=="mysql"||c.Driver=="mariadb"||c.Driver=="tidb"{return string(rune(96))+s+string(rune(96))};return "\""+s+"\""}
func(c Config) read(ctx context.Context,fn func(context.Context,*sql.Tx)error)error{
 ctx,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel()
 pool,e:=c.open();if e!=nil{return e};defer pool.Close()
 if e=pool.PingContext(ctx);e!=nil{return errors.New("database connection failed")}
 tx,e:=pool.BeginTx(ctx,&sql.TxOptions{ReadOnly:c.Driver!="oracle"&&c.Driver!="sqlserver"});if e!=nil{return errors.New("read-only transaction unavailable")};defer tx.Rollback()
 if c.Driver=="oracle"{if _,e=tx.ExecContext(ctx,"SET TRANSACTION READ ONLY");e!=nil{return errors.New("Oracle read-only transaction unavailable")}}
 if c.Driver=="sqlserver"{if e=checkSQLServerReader(ctx,tx);e!=nil{return e}}
 if e=fn(ctx,tx);e!=nil{return e};if e=tx.Rollback();e!=nil{return errors.New("read-only transaction cleanup failed")};return nil
}
func(c Config) Test(ctx context.Context)error{if c.Driver=="rest"{_,e:=c.fetchREST(ctx);return e};return c.read(ctx,func(ctx context.Context,tx *sql.Tx)error{var n int;if tx.QueryRowContext(ctx,c.probeSQL()).Scan(&n)!=nil||n!=1{return errors.New("connection probe failed")};return nil})}
func(c Config) views(ctx context.Context,tx *sql.Tx)([]View,error){
 var q string;var args []any
 switch c.Driver{
 case "oracle":q="select view_name from all_views where owner=:1 order by view_name fetch first 201 rows only";args=[]any{c.Schema}
 case "sqlserver":q="select top (201) table_name from information_schema.views where table_schema=@p1 order by table_name";args=[]any{c.Schema}
 case "sqlite":q="select name from sqlite_schema where type='view' order by name limit 201"
 case "postgres":q="select table_name from information_schema.views where table_schema=$1 order by table_name limit 201";args=[]any{c.Schema}
 default:q="select table_name from information_schema.views where table_schema=database() order by table_name limit 201"
 }
 rows,e:=tx.QueryContext(ctx,q,args...);if e!=nil{return nil,errors.New("view discovery failed")}
 names:=[]string{};for rows.Next(){var n string;if rows.Scan(&n)!=nil{rows.Close();return nil,errors.New("view discovery failed")};if ident.MatchString(n){names=append(names,n)}};e=rows.Err();rows.Close();if e!=nil||len(names)>200{return nil,errors.New("too many views or discovery failed")}
 out:=[]View{}
 for _,name:=range names{
  switch c.Driver{
  case "oracle":q="select column_name,data_type from all_tab_columns where owner=:1 and table_name=:2 order by column_id fetch first 201 rows only";args=[]any{c.Schema,name}
  case "sqlserver":q="select top (201) column_name,data_type from information_schema.columns where table_schema=@p1 and table_name=@p2 order by ordinal_position";args=[]any{c.Schema,name}
  case "sqlite":q="select name,type from pragma_table_info(?) limit 201";args=[]any{name}
  case "postgres":q="select column_name,data_type from information_schema.columns where table_schema=$1 and table_name=$2 order by ordinal_position limit 201";args=[]any{c.Schema,name}
  default:q="select column_name,data_type from information_schema.columns where table_schema=database() and table_name=? order by ordinal_position limit 201";args=[]any{name}
  }
  cols,e:=tx.QueryContext(ctx,q,args...);if e!=nil{return nil,errors.New("column discovery failed")}
  v:=View{Name:name,Columns:[]Column{}};for cols.Next(){var x Column;if cols.Scan(&x.Name,&x.Type)!=nil{cols.Close();return nil,errors.New("column discovery failed")};if ident.MatchString(x.Name){v.Columns=append(v.Columns,x)}};e=cols.Err();cols.Close();if e!=nil||len(v.Columns)>200{return nil,errors.New("too many columns or discovery failed")};out=append(out,v)
 };return out,nil
}
func(c Config) Discover(ctx context.Context)([]View,error){if c.Driver=="rest"{return c.discoverREST(ctx)};var out []View;e:=c.read(ctx,func(ctx context.Context,tx *sql.Tx)error{var e error;out,e=c.views(ctx,tx);return e});return out,e}
func(c Config) Snapshot(ctx context.Context)([]byte,error){
 if !c.Approved||!c.Enabled||c.Private!=nil{return nil,errors.New("source not approved for catalog")}
 if c.Driver=="rest"{return c.snapshotREST(ctx)}
 result:=catalog.Snapshot{Offerings:[]catalog.Item{}}
 e:=c.read(ctx,func(ctx context.Context,tx *sql.Tx)error{
  views,e:=c.views(ctx,tx);if e!=nil{return e};allowed:=map[string]bool{}
  for _,v:=range views{if v.Name==c.View{for _,col:=range v.Columns{allowed[col.Name]=true}}}
  m:=c.Mapping;fields:=[]string{m.SKU,m.Name,m.Category,m.Description,m.Price,m.Stock,m.Currency,m.Kind,m.Image};parts:=[]string{}
  for _,x:=range fields{if x==""{parts=append(parts,"NULL");continue};if !allowed[x]{return errors.New("mapped view or column no longer exists")};parts=append(parts,c.quote(x))}
  if c.Driver=="sqlserver"{var n int;if tx.QueryRowContext(ctx,"select count(*) from fn_my_permissions(@p1, 'OBJECT') where permission_name in ('INSERT','UPDATE','DELETE','ALTER','CONTROL','EXECUTE')",c.Schema+"."+c.View).Scan(&n)!=nil||n!=0{return errors.New("SQL Server view is not read-only")}}
  relation:=c.quote(c.View);if c.Driver=="postgres"||c.Driver=="oracle"||c.Driver=="sqlserver"{relation=c.quote(c.Schema)+"."+relation}
  q:="select "+strings.Join(parts,",")+" from "+relation+" limit 20001"
  if c.Driver=="oracle"{q="select "+strings.Join(parts,",")+" from "+relation+" fetch first 20001 rows only"}
  if c.Driver=="sqlserver"{q="select top (20001) "+strings.Join(parts,",")+" from "+relation}
  rows,e:=tx.QueryContext(ctx,q);if e!=nil{return errors.New("catalog read failed")};defer rows.Close()
  bytes:=0
  for rows.Next(){var v [9]sql.NullString;if rows.Scan(&v[0],&v[1],&v[2],&v[3],&v[4],&v[5],&v[6],&v[7],&v[8])!=nil{return errors.New("invalid source row")}
   for _,x:=range v{bytes+=len(x.String)};if bytes>12*1024*1024||len(result.Offerings)>=20000{return errors.New("snapshot limit exceeded")}
   x:=catalog.Item{SKU:v[0].String,Name:v[1].String,Category:m.DefaultCategory,Currency:m.DefaultCurrency,Kind:"product",Published:true}
   if v[2].Valid{x.Category=v[2].String};if v[3].Valid{x.Description=&v[3].String};if v[4].Valid{n:=json.Number(v[4].String);x.Price=&n}
   if v[5].Valid{n,e:=strconv.ParseInt(v[5].String,10,64);if e!=nil{return errors.New("invalid stock")};x.Stock=&n}
   if v[6].Valid{x.Currency=v[6].String};if v[7].Valid{x.Kind=v[7].String};if v[8].Valid&&v[8].String!=""{if !c.validImage(v[8].String){return errors.New("invalid mapped image reference")};x.ImageRef=&v[8].String};result.Offerings=append(result.Offerings,x)
  };if rows.Err()!=nil||len(result.Offerings)==0{return errors.New("empty or incomplete snapshot")};return nil
 });if e!=nil{return nil,e};return json.Marshal(result)
}

var oracleService=regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$")
func(c Config) probeSQL()string{if c.Driver=="oracle"{return "select 1 from dual"};return "select 1"}
// SQL Server requires restricted SELECT-only grants. Its driver does not
// support a read-only transaction option; reject broad write privileges.
func checkSQLServerReader(ctx context.Context,tx *sql.Tx)error{
 var n int
 q:="select count(*) from fn_my_permissions(NULL, 'DATABASE') where permission_name in ('CONTROL','ALTER','INSERT','UPDATE','DELETE','EXECUTE','CREATE TABLE','CREATE VIEW','ALTER ANY SCHEMA','ALTER ANY USER','IMPERSONATE ANY USER')"
 if tx.QueryRowContext(ctx,q).Scan(&n)!=nil||n!=0{return errors.New("SQL Server account must not have broad write privileges")};return nil
}
