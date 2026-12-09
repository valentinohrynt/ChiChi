package requests

import(
 "bytes"
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "math"
 "net/http"
 "net/url"
 "regexp"
 "strings"
 "time"

 "app/services/agent"
 "app/services/gateways"
 "go.laravel.com/crypt"
 "go.laravel.com/db"
)
type Config struct{Enabled bool;Mode,URL,Token string}
type Scope struct{MessageID int64;Scope,Gateway string;Message gateways.Message}
type Row struct{
 ID string `json:"id"`
 Scope string `json:"-"`
 GatewayID string `db:"gateway_id" json:"gateway"`
 ReviewMessageID int64 `json:"review_message_id"`
 ConfirmationMessageID *int64 `json:"-"`
 Kind string `json:"kind"`
 Status string `json:"status"`
 CodeHash string `json:"-"`
 Details string `json:"-"`
 RouteHash string `json:"-"`
 ExternalID *string `db:"external_id" json:"external_id"`
 ExpiresAt time.Time `json:"expires_at"`
}
type Line struct{SKU,Name,Kind,Currency string;Quantity int64;PriceMinor *int64}
type Details struct{Items []Line;Slot *string;Currency string;TotalMinor *int64;Code string}
var command=regexp.MustCompile("(?i)^(CONFIRM|CANCEL) ([A-F0-9]{12})$")
func Command(text string)(string,string,bool){m:=command.FindStringSubmatch(strings.TrimSpace(text));if len(m)!=3{return "","",false};return strings.ToUpper(m[1]),strings.ToUpper(m[2]),true}
func hash(s string)string{h:=sha256.Sum256([]byte(s));return hex.EncodeToString(h[:])}
func random(n int)(string,error){b:=make([]byte,n);_,e:=rand.Read(b);return hex.EncodeToString(b),e}
func(c Config) route()(string,error){
 if !c.Enabled||(c.Mode!="local"&&c.Mode!="http"){return "",errors.New("requests disabled")}
 if c.Mode=="http"{u,e:=url.Parse(c.URL);if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.Fragment!=""{return "",errors.New("invalid HTTPS request endpoint")}}
 return hash(c.Mode+"\x00"+c.URL),nil
}
func current(ctx context.Context,sku string)(agent.Offering,error){return db.SelectOne[agent.Offering](ctx,"select sku,kind,name,category,description,price_minor,currency,stock from chichi_offerings where sku=? and published=?",sku,true)}
func equalPrice(a,b *int64)bool{return a==nil&&b==nil||a!=nil&&b!=nil&&*a==*b}
func(c Config) Prepare(ctx context.Context,scope Scope,args agent.RequestArgs)(string,error){
 route,e:=c.route();if e!=nil{return "",e}
 if args.Kind!="checkout"&&args.Kind!="booking"&&args.Kind!="quotation"||len(args.Items)==0||len(args.Items)>5{return "",errors.New("invalid request")}
 if args.Kind=="booking"{if args.Slot==nil{return "",errors.New("requested time required")};t,e:=time.Parse(time.RFC3339,*args.Slot);if e!=nil||!t.After(time.Now()){return "",errors.New("future time with timezone required")}}else if args.Slot!=nil{return "",errors.New("unexpected time")}
 d:=Details{Slot:args.Slot};seen:=map[string]bool{};var total int64
 for _,item:=range args.Items{
  if item.Quantity<1||item.Quantity>100||seen[item.SKU]{return "",errors.New("invalid SKU or quantity")};seen[item.SKU]=true
  o,e:=current(ctx,item.SKU);if e!=nil{return "",errors.New("SKU not available")}
  if args.Kind=="booking"&&o.Kind!="service"||args.Kind=="checkout"&&(o.Kind!="product"||o.PriceMinor==nil||o.Stock==nil||*o.Stock<item.Quantity){return "",errors.New("price, product or stock not verified")}
  if d.Currency!=""&&d.Currency!=o.Currency{return "",errors.New("mixed currency")}
  d.Currency=o.Currency;d.Items=append(d.Items,Line{o.SKU,o.Name,o.Kind,o.Currency,item.Quantity,o.PriceMinor})
  if o.PriceMinor!=nil{if *o.PriceMinor<0||*o.PriceMinor>(math.MaxInt64-total)/item.Quantity{return "",errors.New("amount overflow")};total+=*o.PriceMinor*item.Quantity}
 }
 if args.Kind=="checkout"{d.TotalMinor=&total}
 var answer string
 e=db.Transaction(ctx,func(ctx context.Context)error{
  existing,e:=db.Select[Row](ctx,"select * from chichi_requests where review_message_id=?",scope.MessageID);if e!=nil{return e}
  if len(existing)>0{
   row:=existing[0];if row.Status!="draft"||row.Scope!=scope.Scope||row.ExpiresAt.Before(time.Now()){return errors.New("review no longer active")}
   old,e:=details(ctx,row);if e!=nil{return e};answer=review(row.Kind,old);return nil
  }
  n,e:=db.SelectOne[int64](ctx,"select count(*) from chichi_requests where scope=? and status in ('processing','unknown')",scope.Scope);if e!=nil{return e};if n>0{return errors.New("earlier request needs reconciliation")}
  now:=time.Now().UTC();if _,e=db.Exec(ctx,"update chichi_requests set status='superseded',updated_at=? where scope=? and status='draft'",now,scope.Scope);e!=nil{return e}
  code,e:=random(6);if e!=nil{return e};d.Code=strings.ToUpper(code);id,e:=random(16);if e!=nil{return e}
  raw,e:=json.Marshal(d);if e!=nil{return e};sealed,e:=crypt.EncryptString(ctx,string(raw));if e!=nil{return e}
  _,e=db.Exec(ctx,"insert into chichi_requests (id,scope,gateway_id,review_message_id,kind,status,code_hash,details,route_hash,expires_at,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?)",id,scope.Scope,scope.Gateway,scope.MessageID,args.Kind,"draft",hash(d.Code),sealed,route,now.Add(15*time.Minute),now,now)
  if e==nil{answer=review(args.Kind,d)};return e
 });return answer,e
}
func details(ctx context.Context,row Row)(Details,error){var d Details;raw,e:=crypt.DecryptString(ctx,row.Details);if e!=nil{return d,e};e=json.Unmarshal([]byte(raw),&d);return d,e}
func amount(v int64)string{return fmt.Sprintf("%d.%02d",v/100,v%100)}
func review(kind string,d Details)string{
 lines:=[]string{strings.ToUpper(kind)+" REQUEST REVIEW / TINJAUAN PERMINTAAN"}
 for _,i:=range d.Items{p:="quote required";if i.PriceMinor!=nil{p=i.Currency+" "+amount(*i.PriceMinor)+" / unit"};lines=append(lines,fmt.Sprintf("%s (%s) × %d — %s",i.Name,i.SKU,i.Quantity,p))}
 if d.TotalMinor!=nil{lines=append(lines,"Item subtotal: "+d.Currency+" "+amount(*d.TotalMinor))}
 if d.Slot!=nil{lines=append(lines,"Requested time: "+*d.Slot)}
 lines=append(lines,"No payment, inventory reservation or confirmed appointment yet.","Reply exactly / Balas persis: CONFIRM "+d.Code,"Cancel / Batal: CANCEL "+d.Code,"Expires in 15 minutes from creation.")
 return strings.Join(lines,"\n")
}
func receipt(row Row)string{
 status:=row.Status
 switch status{case "received":status="received for business review; not paid or guaranteed booked";case "processing","unknown":status="outcome uncertain; contact staff and do not repeat";case "confirmed":status="confirmed by business system; payment not verified"}
 return "Request "+row.ID+": "+status+"."
}
func(c Config) Apply(ctx context.Context,s Scope,action,code string)(string,error){
 route,e:=c.route();if e!=nil{return "Request processing is disabled.",nil}
 rows,e:=db.Select[Row](ctx,"select * from chichi_requests where scope=? and code_hash=? limit 2",s.Scope,hash(code));if e!=nil{return "",e};if len(rows)!=1{return "No matching request in this conversation.",nil}
 row:=rows[0];if row.Status!="draft"{return receipt(row),nil}
 var delivered struct{Answer *string;Status string;RemoteChange *string;OutgoingChange *string}
 delivered,e=db.SelectOne[struct{Answer *string;Status string;RemoteChange *string;OutgoingChange *string}](ctx,"select answer,status,remote_change,outgoing_change from chichi_messages where id=? and scope=?",row.ReviewMessageID,s.Scope)
 if e!=nil||delivered.Status!="sent"||delivered.Answer==nil||delivered.RemoteChange!=nil||delivered.OutgoingChange!=nil{return "Review not delivered.",nil}
 answer,e:=crypt.DecryptString(ctx,*delivered.Answer);if e!=nil{return "",e};if !strings.Contains(answer,"CONFIRM "+code){return "Review not delivered.",nil}
 if !row.ExpiresAt.After(time.Now()){_,e=db.Exec(ctx,"update chichi_requests set status='expired',updated_at=? where id=? and status='draft'",time.Now().UTC(),row.ID);return "Review expired.",e}
 if action=="CANCEL"{_,e=db.Exec(ctx,"update chichi_requests set status='cancelled',updated_at=? where id=? and status='draft'",time.Now().UTC(),row.ID);return "Request cancelled.",e}
 if action!="CONFIRM"||route!=row.RouteHash{return "Request destination changed or invalid.",nil}
 d,e:=details(ctx,row);if e!=nil{return "",e}
 state:="received";if c.Mode=="http"{state="processing"}
 changed:=false;invalid:=false
 e=db.Transaction(ctx,func(ctx context.Context)error{
  for _,line:=range d.Items{o,e:=current(ctx,line.SKU);if e!=nil||o.Kind!=line.Kind||o.Currency!=line.Currency||!equalPrice(o.PriceMinor,line.PriceMinor)||row.Kind=="checkout"&&(o.Stock==nil||*o.Stock<line.Quantity){invalid=true;break}}
  if d.Slot!=nil{t,e:=time.Parse(time.RFC3339,*d.Slot);if e!=nil||!t.After(time.Now()){invalid=true}}
  if invalid{_,e:=db.Exec(ctx,"update chichi_requests set status='changed',updated_at=? where id=? and status='draft'",time.Now().UTC(),row.ID);return e}
  res,e:=db.Exec(ctx,"update chichi_requests set status=?,confirmation_message_id=?,updated_at=? where id=? and status='draft'",state,s.MessageID,time.Now().UTC(),row.ID);if e!=nil{return e};n,e:=res.RowsAffected();changed=n==1;return e
 });if e!=nil{return "",e};if invalid{return "Catalog or time changed. Please request a new review.",nil}
 if !changed{r,e:=db.SelectOne[Row](ctx,"select * from chichi_requests where id=?",row.ID);return receipt(r),e}
 row.Status=state
 if state=="processing"{
  d.Code="";body,_:=json.Marshal(map[string]any{"request_id":row.ID,"kind":row.Kind,"gateway_id":s.Gateway,"account_id":s.Message.Account,"conversation_id":s.Message.Chat,"sender_id":s.Message.Sender,"details":d})
  row.Status="unknown"
  req,e:=http.NewRequestWithContext(ctx,"POST",c.URL,bytes.NewReader(body))
  if e==nil{
   req.Header.Set("Content-Type","application/json");req.Header.Set("Idempotency-Key",row.ID);if c.Token!=""{req.Header.Set("Authorization","Bearer "+c.Token)}
   client:=&http.Client{Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return errors.New("redirect denied")}}
   resp,e:=client.Do(req);if e==nil{
    raw,e:=io.ReadAll(io.LimitReader(resp.Body,65537));resp.Body.Close();var response struct{Status string;RequestID string `json:"request_id"`}
    if e==nil&&len(raw)<=65536&&json.Unmarshal(raw,&response)==nil{
     if (resp.StatusCode==200||resp.StatusCode==201)&&(response.Status=="accepted"||response.Status=="confirmed")&&gateways.ValidRemoteID(response.RequestID){row.Status="received";if response.Status=="confirmed"{row.Status="confirmed"};row.ExternalID=&response.RequestID
     }else if (resp.StatusCode==400||resp.StatusCode==422)&&response.Status=="rejected"{row.Status="rejected"}
    }
   }
  }
  _,e=db.Exec(ctx,"update chichi_requests set status=?,external_id=?,updated_at=? where id=? and status='processing'",row.Status,row.ExternalID,time.Now().UTC(),row.ID);if e!=nil{return "",e}
 }
 return receipt(row),nil
}
