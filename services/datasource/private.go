package datasource
import("context";"database/sql";"errors";"regexp";"strings";"unicode/utf8";"app/services/gateways")
type PrivatePolicy struct{
 Gateway string `json:"gateway"`;Account string `json:"account"`;Channel string `json:"channel"`;IdentityColumn string `json:"identity_column"`;IdentityFormat string `json:"identity_format"`;ReferenceColumn string `json:"reference_column"`;StatusColumn string `json:"status_column"`
}
var digits=regexp.MustCompile("^[0-9]{1,32}$")
var phoneJID=regexp.MustCompile("^[0-9]{6,20}@s[.]whatsapp[.]net$")
var referencePattern=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._/-]{0,79}$")
func(c Config) validatePrivate()error{
 p:=c.Private;if c.Driver=="rest"||c.Interval!=0||c.Mapping.Image!=""||c.ImageOrigin!=""{return errors.New("private sources must be SQL with no sync or images")}
 if c.Enabled&&!c.Approved{return errors.New("private approval required")}
 if !c.Approved{return nil}
 if !sourceID.MatchString(p.Gateway)||!gateways.ValidRemoteID(p.Account)||!ident.MatchString(c.View)||!ident.MatchString(p.IdentityColumn)||!ident.MatchString(p.ReferenceColumn)||!ident.MatchString(p.StatusColumn){return errors.New("private view policy incomplete")}
 if p.IdentityColumn==p.ReferenceColumn||p.IdentityColumn==p.StatusColumn||p.ReferenceColumn==p.StatusColumn{return errors.New("private columns must be distinct")}
 if p.Channel=="gowa"&&(p.IdentityFormat=="jid"||p.IdentityFormat=="digits"){return nil}
 if p.Channel=="gramrift"&&p.IdentityFormat=="digits"&&digits.MatchString(p.Account){return nil}
 return errors.New("unsupported customer identity format")
}
func(c Config) mappedColumns()[]string{if c.Private!=nil{p:=c.Private;return []string{p.IdentityColumn,p.ReferenceColumn,p.StatusColumn}};m:=c.Mapping;return []string{m.SKU,m.Name,m.Category,m.Description,m.Price,m.Stock,m.Currency,m.Kind,m.Image}}
func(c Config) identity(gateway string,g gateways.Connection,m gateways.Message)(string,bool){
 p:=c.Private;if p==nil||!c.Enabled||!c.Approved||p.Gateway!=gateway||p.Account!=m.Account||p.Channel!=g.Type||!g.AllowsMessage(m)||!g.InboundSenderPolicyConfigured(){return "",false}
 if g.Type=="gowa"&&phoneJID.MatchString(m.Sender){if p.IdentityFormat=="jid"{return m.Sender,true};if p.IdentityFormat=="digits"{return strings.SplitN(m.Sender,"@",2)[0],true}}
 if g.Type=="gramrift"&&p.IdentityFormat=="digits"&&digits.MatchString(m.Sender){return m.Sender,true};return "",false
}
func Eligible(ctx context.Context,gateway string,g gateways.Connection,m gateways.Message)(bool,error){
 rows,e:=list(ctx);if e!=nil{return false,e};for _,r:=range rows{c,e:=decode(ctx,r);if e!=nil{return false,e};if _,ok:=c.identity(gateway,g,m);ok{return true,nil}};return false,nil
}
type PrivateResult struct{Text,Source,Revision string}
func Lookup(ctx context.Context,gateway string,g gateways.Connection,m gateways.Message,ref string)(PrivateResult,error){
 if !referencePattern.MatchString(ref)||!containsReference(m.Text,ref){return PrivateResult{Text:"Please provide an exact order or booking reference."},nil}
 rows,e:=list(ctx);if e!=nil{return PrivateResult{},e}
 matches:=[]PrivateResult{}
 for _,r:=range rows{c,e:=decode(ctx,r);if e!=nil{return PrivateResult{},e};identity,ok:=c.identity(gateway,g,m);if !ok{continue}
  text,e:=c.lookup(ctx,identity,ref);if e!=nil{return PrivateResult{},e};if text!=""{matches=append(matches,PrivateResult{Text:text,Source:r.ID,Revision:r.Revision})}
 }
 if len(matches)!=1{return PrivateResult{Text:"No unique status was found for this reference in your account."},nil};return matches[0],nil
}
func(c Config) lookup(ctx context.Context,identity,ref string)(string,error){
 var result string
 e:=c.read(ctx,func(ctx context.Context,tx *sql.Tx)error{
  views,e:=c.views(ctx,tx);if e!=nil{return e};allowed:=map[string]bool{};for _,v:=range views{if v.Name==c.View{for _,x:=range v.Columns{allowed[x.Name]=true}}}
  p:=c.Private;for _,x:=range c.mappedColumns(){if !allowed[x]{return errors.New("private view changed")}}
  relation:=c.quote(c.View);if c.Driver=="oracle"||c.Driver=="postgres"||c.Driver=="sqlserver"{relation=c.quote(c.Schema)+"."+relation}
  if c.Driver=="sqlserver"{var n int;if tx.QueryRowContext(ctx,"select count(*) from fn_my_permissions(@p1, 'OBJECT') where permission_name in ('INSERT','UPDATE','DELETE','ALTER','CONTROL','EXECUTE')",c.Schema+"."+c.View).Scan(&n)!=nil||n!=0{return errors.New("private view not read-only")}}
  a,b:="?","?";if c.Driver=="oracle"{a,b=":1",":2"}else if c.Driver=="postgres"{a,b="$1","$2"}else if c.Driver=="sqlserver"{a,b="@p1","@p2"}
  fields:=c.quote(p.IdentityColumn)+","+c.quote(p.ReferenceColumn)+","+c.quote(p.StatusColumn);where:=" from "+relation+" where "+c.quote(p.IdentityColumn)+"="+a+" and "+c.quote(p.ReferenceColumn)+"="+b
  q:="select "+fields+where+" limit 2";if c.Driver=="oracle"{q="select "+fields+where+" fetch first 2 rows only"}else if c.Driver=="sqlserver"{q="select top (2) "+fields+where}
  rows,e:=tx.QueryContext(ctx,q,identity,ref);if e!=nil{return errors.New("private status read failed")};defer rows.Close()
  count:=0;for rows.Next(){count++;var owner,key,status sql.NullString;if rows.Scan(&owner,&key,&status)!=nil{return errors.New("invalid private row")};if !owner.Valid||!key.Valid||owner.String!=identity||key.String!=ref||!status.Valid||!utf8.ValidString(status.String)||utf8.RuneCountInString(status.String)>200||strings.ContainsAny(status.String,"\r\n")||strings.TrimSpace(status.String)==""{return errors.New("private status cannot be verified")};result="Reference: "+key.String+"\nStatus: "+status.String}
  if rows.Err()!=nil{return errors.New("private read incomplete")};if count!=1{result=""};return nil
 });return result,e
}
func PrivateStillAllowed(ctx context.Context,source,revision,gateway string,g gateways.Connection,m gateways.Message)bool{r,c,e:=Get(ctx,source);if e!=nil||r.Revision!=revision{return false};_,ok:=c.identity(gateway,g,m);return ok}

func containsReference(text,ref string)bool{
 // The model cannot invent a reference; the exact reference must occur as a
 // complete token in the current inbound message.
 for _,v:=range strings.FieldsFunc(text,func(r rune)bool{return !(r>='A'&&r<='Z'||r>='a'&&r<='z'||r>='0'&&r<='9'||r=='.'||r=='_'||r=='/'||r=='-')}){if strings.Trim(v,".")==ref{return true}}
 return false
}
